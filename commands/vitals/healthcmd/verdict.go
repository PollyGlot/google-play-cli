package healthcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/vitals"
)

type Verdict string

const (
	Healthy          Verdict = "healthy"
	Degraded         Verdict = "degraded"
	InsufficientData Verdict = "insufficient_data"
)

const (
	SourcePlay = "play"
	SourceFlag = "flag"
)

const DefaultMinUsers = 1000

const DefaultMaxAgeDays = 5

type gauge struct {
	SetName  string
	Metric   string
	Flag     string
	PlayRate float64
}

var gauges = []gauge{
	{SetName: "crashrate", Metric: "userPerceivedCrashRate", Flag: "crash-threshold", PlayRate: 0.0109},
	{SetName: "anrrate", Metric: "userPerceivedAnrRate", Flag: "anr-threshold", PlayRate: 0.0047},
}

const distinctUsersMetric = "distinctUsers"

type Threshold struct {
	Rate   float64 `json:"rate"`
	Source string  `json:"source"`
}

type Window struct {
	Period   string `json:"aggregationPeriod"`
	Date     string `json:"date"`
	TimeZone string `json:"timeZone,omitempty"`
	AgeDays  *int   `json:"ageDays,omitempty"`
}

type Reading struct {
	Metric        string    `json:"metric"`
	VersionCode   string    `json:"versionCode"`
	MetricSet     string    `json:"metricSet"`
	Value         *float64  `json:"value"`
	DistinctUsers *float64  `json:"distinctUsers"`
	Threshold     Threshold `json:"threshold"`
	Window        Window    `json:"window"`
	Stale         bool      `json:"stale"`
	Verdict       Verdict   `json:"verdict"`
}

type ReleaseRef struct {
	Name         string   `json:"name"`
	VersionCodes []string `json:"versionCodes"`
	UserFraction float64  `json:"userFraction,omitempty"`
}

type Report struct {
	Package  string     `json:"package"`
	Track    string     `json:"track"`
	Release  ReleaseRef `json:"release"`
	Verdict  Verdict    `json:"verdict"`
	MinUsers int        `json:"minDistinctUsers"`
	MaxAge   int        `json:"maxAgeDays"`
	Metrics  []Reading  `json:"metrics"`
}

func ParseThreshold(flag, spec string) (float64, error) {
	s := strings.TrimSpace(spec)
	number := s
	if trimmed, ok := strings.CutSuffix(s, "%"); ok {
		number = strings.TrimSpace(trimmed) + "e-2"
	}
	v, err := strconv.ParseFloat(number, 64)
	if err != nil || !(v > 0 && v < 1) {
		return 0, exit.Usagef("invalid --%s %q (want a rate above 0%% and below 100%%, as a fraction like 0.0109 or a percentage like 1.09%%)", flag, spec)
	}
	return v, nil
}

func read(g gauge, threshold Threshold, window Window, tl vitals.Timeline, versionCodes []string, in Input) ([]Reading, error) {
	byCode := make(map[string]vitals.Row, len(tl.Rows))
	for _, row := range tl.Rows {
		byCode[row.Dimensions["versionCode"]] = row
	}
	out := make([]Reading, 0, len(versionCodes))
	for _, vc := range versionCodes {
		r := Reading{Metric: g.Metric, VersionCode: vc, MetricSet: g.SetName, Threshold: threshold, Window: window, Verdict: InsufficientData}
		row, ok := byCode[vc]
		if !ok {
			out = append(out, r)
			continue
		}
		rate, rateOK, err := decimal(row.Metrics, g.Metric)
		if err != nil {
			return nil, fmt.Errorf("vitals health: %s of versionCode %s: %w", g.Metric, vc, err)
		}
		users, usersOK, err := decimal(row.Metrics, distinctUsersMetric)
		if err != nil {
			return nil, fmt.Errorf("vitals health: %s of versionCode %s: %w", distinctUsersMetric, vc, err)
		}
		if rateOK {
			r.Value = &rate
		}
		if usersOK {
			r.DistinctUsers = &users
		}
		switch {
		case !rateOK || !usersOK || users < float64(in.MinUsers):
		case rate > threshold.Rate:
			r.Verdict = Degraded
		case window.AgeDays != nil && *window.AgeDays > in.MaxAgeDays:
			r.Stale = true
		default:
			r.Verdict = Healthy
		}
		out = append(out, r)
	}
	return out, nil
}

func decimal(metrics map[string]string, metric string) (float64, bool, error) {
	s, present := metrics[metric]
	if !present {
		return 0, false, nil
	}
	if strings.TrimSpace(s) == "" {
		return 0, true, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false, fmt.Errorf("decode decimal %q: %w", s, err)
	}
	return v, true, nil
}

func overall(readings []Reading) Verdict {
	if len(readings) == 0 {
		return InsufficientData
	}
	verdict := Healthy
	for _, r := range readings {
		switch r.Verdict {
		case Degraded:
			return Degraded
		case InsufficientData:
			verdict = InsufficientData
		case Healthy:
		}
	}
	return verdict
}

func Outcome(rep Report) error {
	switch rep.Verdict {
	case Degraded:
		return exit.Findingsf("vitals health: release %s on track %s is degraded: %s", releaseLabel(rep.Release), rep.Track, summarize(rep.Metrics, Degraded, rep.MaxAge))
	case InsufficientData:
		return exit.InsufficientDataf("vitals health: not enough data yet to judge release %s on track %s: %s; re-run once Play reports more",
			releaseLabel(rep.Release), rep.Track, summarize(rep.Metrics, InsufficientData, rep.MaxAge))
	case Healthy:
	}
	return nil
}

func summarize(readings []Reading, v Verdict, maxAge int) string {
	var parts []string
	for _, r := range readings {
		if r.Verdict != v {
			continue
		}
		switch {
		case r.Window.Date == "":
			parts = append(parts, fmt.Sprintf("%s has no complete DAILY day reported yet for versionCode %s", r.Metric, r.VersionCode))
		case r.Value == nil || r.DistinctUsers == nil:
			parts = append(parts, fmt.Sprintf("%s has no data for versionCode %s on %s", r.Metric, r.VersionCode, r.Window.Date))
		case r.Stale:
			parts = append(parts, fmt.Sprintf("the last complete day of %s is %s, %d days old, over the limit of %d (versionCode %s)", r.Metric, r.Window.Date, *r.Window.AgeDays, maxAge, r.VersionCode))
		case v == Degraded:
			parts = append(parts, fmt.Sprintf("%s %s over the %s threshold (versionCode %s)", r.Metric, percent(*r.Value), percent(r.Threshold.Rate), r.VersionCode))
		default:
			parts = append(parts, fmt.Sprintf("%s of versionCode %s rests on %s distinct users", r.Metric, r.VersionCode, count(r.DistinctUsers)))
		}
	}
	if len(parts) == 0 {
		return "the release lists no versionCode"
	}
	return strings.Join(parts, "; ")
}

func releaseLabel(r ReleaseRef) string {
	codes := "versionCodes " + strings.Join(r.VersionCodes, ",")
	if r.Name == "" {
		return "(" + codes + ")"
	}
	return r.Name + " (" + codes + ")"
}

func percent(v float64) string {
	s := strconv.FormatFloat(v*100, 'f', 4, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + "%"
}

func count(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}
