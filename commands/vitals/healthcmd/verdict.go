package healthcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/PollyGlot/google-play-cli/internal/exit"
	"github.com/PollyGlot/google-play-cli/internal/play/vitals"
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
}

type Reading struct {
	Metric        string    `json:"metric"`
	MetricSet     string    `json:"metricSet"`
	Value         *float64  `json:"value"`
	DistinctUsers *float64  `json:"distinctUsers"`
	Threshold     Threshold `json:"threshold"`
	Window        Window    `json:"window"`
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
	Metrics  []Reading  `json:"metrics"`
}

func ParseThreshold(flag, spec string) (float64, error) {
	s := strings.TrimSpace(spec)
	percent := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
	if err == nil && percent {
		v /= 100
	}
	if err != nil || v <= 0 || v >= 1 {
		return 0, exit.Usagef("invalid --%s %q (want a rate above 0%% and below 100%%, as a fraction like 0.0109 or a percentage like 1.09%%)", flag, spec)
	}
	return v, nil
}

func read(g gauge, threshold Threshold, window Window, tl vitals.Timeline, versionCodes []string, minUsers int) (Reading, error) {
	r := Reading{Metric: g.Metric, MetricSet: g.SetName, Threshold: threshold, Window: window}
	wanted := make(map[string]bool, len(versionCodes))
	for _, vc := range versionCodes {
		wanted[vc] = true
	}
	var users, weighted float64
	seen := false
	for _, row := range tl.Rows {
		if !wanted[row.Dimensions["versionCode"]] {
			continue
		}
		rate, rateOK, err := decimal(row.Metrics[g.Metric])
		if err != nil {
			return Reading{}, fmt.Errorf("vitals health: %s of versionCode %s: %w", g.Metric, row.Dimensions["versionCode"], err)
		}
		n, usersOK, err := decimal(row.Metrics[distinctUsersMetric])
		if err != nil {
			return Reading{}, fmt.Errorf("vitals health: %s of versionCode %s: %w", distinctUsersMetric, row.Dimensions["versionCode"], err)
		}
		if !rateOK || !usersOK {
			continue
		}
		seen = true
		users += n
		weighted += rate * n
	}
	if !seen {
		r.Verdict = InsufficientData
		return r, nil
	}
	r.DistinctUsers = &users
	if users > 0 {
		value := weighted / users
		r.Value = &value
	}
	switch {
	case r.Value == nil || users < float64(minUsers):
		r.Verdict = InsufficientData
	case *r.Value > threshold.Rate:
		r.Verdict = Degraded
	default:
		r.Verdict = Healthy
	}
	return r, nil
}

func decimal(s string) (float64, bool, error) {
	if strings.TrimSpace(s) == "" {
		return 0, false, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false, fmt.Errorf("decode decimal %q: %w", s, err)
	}
	return v, true, nil
}

func overall(readings []Reading) Verdict {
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

func outcome(rep Report) error {
	switch rep.Verdict {
	case Degraded:
		return exit.Findingsf("vitals health: release %s on track %s is degraded: %s", releaseLabel(rep.Release), rep.Track, summarize(rep.Metrics, Degraded))
	case InsufficientData:
		return exit.InsufficientDataf("vitals health: not enough data yet to judge release %s on track %s: %s; re-run once Play reports more",
			releaseLabel(rep.Release), rep.Track, summarize(rep.Metrics, InsufficientData))
	case Healthy:
	}
	return nil
}

func summarize(readings []Reading, v Verdict) string {
	var parts []string
	for _, r := range readings {
		if r.Verdict != v {
			continue
		}
		switch {
		case r.Value == nil:
			parts = append(parts, r.Metric+" has no data on "+r.Window.Date)
		case v == Degraded:
			parts = append(parts, fmt.Sprintf("%s %s over the %s threshold", r.Metric, percent(*r.Value), percent(r.Threshold.Rate)))
		default:
			parts = append(parts, fmt.Sprintf("%s rests on %s distinct users", r.Metric, count(r.DistinctUsers)))
		}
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
