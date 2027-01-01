package healthcmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const (
	pkg = "com.example.app"

	rollingTrack = `{"track":"production","releases":[` +
		`{"name":"1.3.0","status":"completed","versionCodes":["130"]},` +
		`{"name":"1.4.0","status":"inProgress","userFraction":0.1,"versionCodes":["140"]}]}`

	fresh = `{"freshnessInfo":{"freshnesses":[` +
		`{"aggregationPeriod":"HOURLY","latestEndTime":{"year":2026,"month":12,"day":5,"hours":9,"timeZone":{"id":"America/Los_Angeles"}}},` +
		`{"aggregationPeriod":"DAILY","latestEndTime":{"year":2026,"month":12,"day":5,"timeZone":{"id":"America/Los_Angeles"}}}]}}`

	noRows = `{"rows":[]}`
)

type row struct {
	versionCode string
	rate        string
	users       string
}

func rows(metric string, rs ...row) string {
	var parts []string
	for _, r := range rs {
		parts = append(parts, fmt.Sprintf(`{"startTime":{"year":2026,"month":12,"day":4,"timeZone":{"id":"America/Los_Angeles"}},"aggregationPeriod":"DAILY",`+
			`"dimensions":[{"dimension":"versionCode","int64Value":%q}],`+
			`"metrics":[{"metric":%q,"decimalValue":{"value":%q}},{"metric":"distinctUsers","decimalValue":{"value":%q}}]}`,
			r.versionCode, metric, r.rate, r.users))
	}
	return `{"rows":[` + strings.Join(parts, ",") + `]}`
}

type world struct {
	track     string
	freshness string
	crash     string
	anr       string
}

func healthy() world {
	return world{
		track: rollingTrack,
		crash: rows("userPerceivedCrashRate", row{"130", "0.05", "90000"}, row{"140", "0.002", "12000"}),
		anr:   rows("userPerceivedAnrRate", row{"130", "0.04", "90000"}, row{"140", "0.001", "12000"}),
	}
}

func (w world) fake() *testkit.Fake {
	return testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		switch {
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			return http.StatusOK, `{"id":"edit-1","expiryTimeSeconds":"1700000000"}`, true
		case c.Method == http.MethodDelete && strings.Contains(c.Path, "/edits/"):
			return http.StatusNoContent, "", true
		case c.Method == http.MethodGet && strings.Contains(c.Path, "/tracks/"):
			return http.StatusOK, w.track, true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "MetricSet"):
			if w.freshness != "" {
				return http.StatusOK, w.freshness, true
			}
			return http.StatusOK, fresh, true
		case strings.HasSuffix(c.Path, "crashRateMetricSet:query"):
			return http.StatusOK, w.crash, true
		case strings.HasSuffix(c.Path, "anrRateMetricSet:query"):
			return http.StatusOK, w.anr, true
		}
		return 0, "", false
	})
}

func newRC(t *testing.T, fake *testkit.Fake, format output.Format) (*kernel.RunContext, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})
	var stdout, stderr bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &stdout, Stderr: &stderr}, kernel.Inputs{Format: format})
	rc.Account = sa
	rc.Scope = token.ReportingScope
	return rc, &stdout, &stderr
}

func onDay(day int) func() time.Time {
	return func() time.Time { return time.Date(2026, time.December, day, 18, 0, 0, 0, time.UTC) }
}

func input() Input {
	return Input{Package: pkg, Track: "production", MinUsers: DefaultMinUsers, MaxAgeDays: DefaultMaxAgeDays, Now: onDay(6)}
}

func reportFrom(t *testing.T, r output.Renderable, err error, stdout *bytes.Buffer) Report {
	t.Helper()
	if err == nil {
		if r == nil {
			t.Fatal("no renderable and no error")
		}
		if rerr := output.Render(stdout, output.FormatJSON, r.Renderers()); rerr != nil {
			t.Fatalf("render: %v", rerr)
		}
	}
	var rep Report
	if jerr := json.Unmarshal(stdout.Bytes(), &rep); jerr != nil {
		t.Fatalf("stdout is not the JSON report (%v):\n%s", jerr, stdout.String())
	}
	return rep
}

func TestRun_healthy_exitsZeroWithMetricsWindowAndPlayThresholds(t *testing.T) {
	fake := healthy().fake()
	rc, stdout, _ := newRC(t, fake, output.FormatJSON)
	r, err := Run(rc, input())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	rep := reportFrom(t, r, err, stdout)
	if rep.Verdict != Healthy {
		t.Fatalf("verdict = %q, want healthy", rep.Verdict)
	}
	if rep.Release.Name != "1.4.0" || strings.Join(rep.Release.VersionCodes, ",") != "140" {
		t.Errorf("release = %+v, want the inProgress 1.4.0 (140)", rep.Release)
	}
	want := map[string]struct {
		value     float64
		threshold float64
	}{
		"userPerceivedCrashRate": {0.002, 0.0109},
		"userPerceivedAnrRate":   {0.001, 0.0047},
	}
	if len(rep.Metrics) != len(want) {
		t.Fatalf("metrics = %+v, want %d", rep.Metrics, len(want))
	}
	for _, m := range rep.Metrics {
		w, ok := want[m.Metric]
		if !ok {
			t.Errorf("unexpected metric %q", m.Metric)
			continue
		}
		if m.Value == nil || *m.Value != w.value {
			t.Errorf("%s value = %v, want %v (versionCode 140 only)", m.Metric, m.Value, w.value)
		}
		if m.DistinctUsers == nil || *m.DistinctUsers != 12000 {
			t.Errorf("%s distinctUsers = %v, want 12000", m.Metric, m.DistinctUsers)
		}
		if m.Threshold != (Threshold{Rate: w.threshold, Source: SourcePlay}) {
			t.Errorf("%s threshold = %+v, want Play's %v", m.Metric, m.Threshold, w.threshold)
		}
		if w := m.Window; w.Period != "DAILY" || w.Date != "2026-12-04" || w.TimeZone != "America/Los_Angeles" || w.AgeDays == nil || *w.AgeDays != 2 {
			t.Errorf("%s window = %+v, want the freshest complete day 2026-12-04, two days old", m.Metric, w)
		}
	}
}

func TestRun_queriesOneDayEndingAtFreshness_slicedByVersionCode(t *testing.T) {
	fake := healthy().fake()
	rc, _, _ := newRC(t, fake, output.FormatJSON)
	if _, err := Run(rc, input()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	queries := 0
	for _, c := range fake.Calls() {
		if !strings.HasSuffix(c.Path, ":query") {
			continue
		}
		queries++
		var body struct {
			Metrics      []string `json:"metrics"`
			Dimensions   []string `json:"dimensions"`
			TimelineSpec struct {
				AggregationPeriod string         `json:"aggregationPeriod"`
				StartTime         map[string]int `json:"startTime"`
				EndTime           map[string]int `json:"endTime"`
			} `json:"timelineSpec"`
		}
		if err := json.Unmarshal(c.Body, &body); err != nil {
			t.Fatalf("query body: %v", err)
		}
		if len(body.Metrics) != 2 || body.Metrics[1] != "distinctUsers" {
			t.Errorf("%s metrics = %v, want [<rate> distinctUsers]", c.Path, body.Metrics)
		}
		if strings.Join(body.Dimensions, ",") != "versionCode" {
			t.Errorf("%s dimensions = %v, want [versionCode]", c.Path, body.Dimensions)
		}
		if body.TimelineSpec.AggregationPeriod != "DAILY" || body.TimelineSpec.StartTime["day"] != 4 || body.TimelineSpec.EndTime["day"] != 5 {
			t.Errorf("%s timeline = %+v, want DAILY 2026-12-04..05", c.Path, body.TimelineSpec)
		}
	}
	if queries != 2 {
		t.Errorf("queries = %d, want 2 (crash rate and ANR rate)", queries)
	}
	for _, c := range fake.Calls() {
		if c.Method == http.MethodPut || c.Method == http.MethodPatch || strings.HasSuffix(c.Path, ":commit") {
			t.Errorf("vitals health must never write: %s %s", c.Method, c.Path)
		}
	}
}

func TestRun_degraded_rendersReportThenExits70(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "0.015", "12000"})
	rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
	r, err := Run(rc, input())
	if code := exit.For(err); code != 70 {
		t.Fatalf("exit = %d (%v), want 70", code, err)
	}
	if r != nil {
		t.Errorf("a degraded run renders its report itself, got a renderable too")
	}
	rep := reportFrom(t, nil, err, stdout)
	if rep.Verdict != Degraded {
		t.Errorf("verdict = %q, want degraded", rep.Verdict)
	}
	if !strings.Contains(err.Error(), "userPerceivedCrashRate 1.5% over the 1.09% threshold") {
		t.Errorf("message = %q, want the breached metric and both rates", err.Error())
	}
}

func TestRun_noDataYet_isInsufficientData_exit71(t *testing.T) {
	w := healthy()
	w.crash, w.anr = noRows, rows("userPerceivedAnrRate", row{"130", "0.001", "90000"})
	rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
	_, err := Run(rc, input())
	if code := exit.For(err); code != 71 {
		t.Fatalf("exit = %d (%v), want 71", code, err)
	}
	if got := exit.Classify(err).Code; got != exit.CodeInsufficientData {
		t.Errorf("diagnostic code = %q, want %q", got, exit.CodeInsufficientData)
	}
	rep := reportFrom(t, nil, err, stdout)
	if rep.Verdict != InsufficientData {
		t.Errorf("verdict = %q, want insufficient_data", rep.Verdict)
	}
	for _, m := range rep.Metrics {
		if m.Value != nil || m.DistinctUsers != nil || m.Verdict != InsufficientData {
			t.Errorf("%s = %+v, want no value and insufficient_data", m.Metric, m)
		}
		if m.Threshold.Rate == 0 || m.Window.Date == "" {
			t.Errorf("%s must still show the threshold and window it would have used: %+v", m.Metric, m)
		}
	}
}

func TestRun_tooFewUsers_isInsufficientData(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "0.002", "400"})
	rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
	_, err := Run(rc, input())
	if code := exit.For(err); code != 71 {
		t.Fatalf("exit = %d (%v), want 71", code, err)
	}
	rep := reportFrom(t, nil, err, stdout)
	if rep.MinUsers != DefaultMinUsers {
		t.Errorf("minDistinctUsers = %d, want %d", rep.MinUsers, DefaultMinUsers)
	}

	in := input()
	in.MinUsers = 100
	rc, _, _ = newRC(t, w.fake(), output.FormatJSON)
	if _, err := Run(rc, in); err != nil {
		t.Errorf("--min-users 100 must accept 400 users, got %v", err)
	}
}

func TestRun_degradedWinsOverInsufficientData(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "0.03", "5000"})
	w.anr = noRows
	rc, _, _ := newRC(t, w.fake(), output.FormatJSON)
	_, err := Run(rc, input())
	if code := exit.For(err); code != 70 {
		t.Fatalf("exit = %d (%v), want 70: a breach with enough users is a breach", code, err)
	}
}

func TestRun_thresholdFlagsOverridePlay_andShowTheirSource(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "0.015", "12000"})
	in := input()
	in.Thresholds = map[string]string{"crash-threshold": "2%", "anr-threshold": "0.0005"}
	rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
	_, err := Run(rc, in)
	if code := exit.For(err); code != 70 {
		t.Fatalf("exit = %d (%v), want 70: the ANR flag lowers its threshold below 0.1%%", code, err)
	}
	rep := reportFrom(t, nil, err, stdout)
	got := map[string]Reading{}
	for _, m := range rep.Metrics {
		got[m.Metric] = m
	}
	if c := got["userPerceivedCrashRate"]; c.Threshold != (Threshold{Rate: 0.02, Source: SourceFlag}) || c.Verdict != Healthy {
		t.Errorf("crash = %+v, want threshold 0.02 from the flag and healthy", c)
	}
	if a := got["userPerceivedAnrRate"]; a.Threshold != (Threshold{Rate: 0.0005, Source: SourceFlag}) || a.Verdict != Degraded {
		t.Errorf("anr = %+v, want threshold 0.0005 from the flag and degraded", a)
	}
}

func TestRun_eachVersionCodeIsJudgedOnItsOwn(t *testing.T) {
	keptOld := `{"track":"production","releases":[{"name":"1.4.0","status":"inProgress","userFraction":0.2,"versionCodes":["140","95"]}]}`
	for name, tc := range map[string]struct {
		crash string
		want  int
		vc140 Verdict
	}{
		"a broken new versionCode under min-users is not hidden by a healthy old one": {
			crash: rows("userPerceivedCrashRate", row{"140", "0.2", "300"}, row{"95", "0.001", "90000"}),
			want:  71, vc140: InsufficientData,
		},
		"a new versionCode with no row yet is insufficient data": {
			crash: rows("userPerceivedCrashRate", row{"95", "0.001", "90000"}),
			want:  71, vc140: InsufficientData,
		},
		"a breached versionCode degrades the release": {
			crash: rows("userPerceivedCrashRate", row{"140", "0.02", "3000"}, row{"95", "0.001", "90000"}),
			want:  70, vc140: Degraded,
		},
		"every versionCode healthy": {
			crash: rows("userPerceivedCrashRate", row{"140", "0.002", "3000"}, row{"95", "0.001", "90000"}),
			want:  0, vc140: Healthy,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := healthy()
			w.track = keptOld
			w.crash = tc.crash
			w.anr = rows("userPerceivedAnrRate", row{"140", "0.001", "3000"}, row{"95", "0.001", "90000"})
			rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
			r, err := Run(rc, input())
			if code := exit.For(err); code != tc.want {
				t.Fatalf("exit = %d (%v), want %d", code, err, tc.want)
			}
			rep := reportFrom(t, r, err, stdout)
			if len(rep.Metrics) != 4 {
				t.Fatalf("metrics = %d readings, want one per metric and versionCode (4)", len(rep.Metrics))
			}
			found := false
			for _, m := range rep.Metrics {
				if m.Metric == "userPerceivedCrashRate" && m.VersionCode == "140" {
					found = true
					if m.Verdict != tc.vc140 {
						t.Errorf("crash of 140 = %+v, want %s", m, tc.vc140)
					}
				}
			}
			if !found {
				t.Errorf("no crash reading for versionCode 140 in %+v", rep.Metrics)
			}
		})
	}
}

func TestRun_releaseWithoutVersionCodes_isInsufficientData(t *testing.T) {
	w := healthy()
	w.track = `{"track":"production","releases":[{"name":"1.4.0","status":"inProgress","userFraction":0.1}]}`
	rc, _, _ := newRC(t, w.fake(), output.FormatJSON)
	_, err := Run(rc, input())
	if code := exit.For(err); code != 71 {
		t.Fatalf("exit = %d (%v), want 71: nothing measured is not healthy", code, err)
	}
	if !strings.Contains(err.Error(), "the release lists no versionCode") {
		t.Errorf("message = %q, want it to say why", err.Error())
	}
}

func TestRun_emptyDecimalIsZero_absentMetricIsNoData(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "", "12000"})
	rc, stdout, _ := newRC(t, w.fake(), output.FormatJSON)
	r, err := Run(rc, input())
	if err != nil {
		t.Fatalf("an empty decimal is 0 (google.type.Decimal), so a crash-free release is healthy, got %v", err)
	}
	rep := reportFrom(t, r, err, stdout)
	if c := rep.Metrics[0]; c.Value == nil || *c.Value != 0 || c.Verdict != Healthy {
		t.Errorf("crash = %+v, want value 0 and healthy", c)
	}

	w.crash = `{"rows":[{"startTime":{"year":2026,"month":12,"day":4},"aggregationPeriod":"DAILY",` +
		`"dimensions":[{"dimension":"versionCode","int64Value":"140"}],` +
		`"metrics":[{"metric":"distinctUsers","decimalValue":{"value":"12000"}}]}]}`
	rc, _, _ = newRC(t, w.fake(), output.FormatJSON)
	if _, err := Run(rc, input()); exit.For(err) != 71 {
		t.Errorf("a row without the rate is no data: exit = %d (%v), want 71", exit.For(err), err)
	}
}

func TestRun_noDailyFreshness_isInsufficientData_withoutQuerying(t *testing.T) {
	w := healthy()
	w.freshness = `{"freshnessInfo":{"freshnesses":[` +
		`{"aggregationPeriod":"HOURLY","latestEndTime":{"year":2026,"month":12,"day":5,"hours":9,"timeZone":{"id":"UTC"}}}]}}`
	fake := w.fake()
	rc, _, _ := newRC(t, fake, output.FormatJSON)
	_, err := Run(rc, input())
	if code := exit.For(err); code != 71 {
		t.Fatalf("exit = %d (%v), want 71: no complete day is known", code, err)
	}
	if !strings.Contains(err.Error(), "no complete DAILY day reported yet") {
		t.Errorf("message = %q, want it to say why", err.Error())
	}
	for _, c := range fake.Calls() {
		if strings.HasSuffix(c.Path, ":query") {
			t.Errorf("no query expected without DAILY freshness: %s %s", c.Method, c.Path)
		}
	}
}

func TestRun_rateExactlyAtThresholdIsHealthy(t *testing.T) {
	w := healthy()
	w.crash = rows("userPerceivedCrashRate", row{"140", "0.0109", "1500"})
	w.anr = rows("userPerceivedAnrRate", row{"140", "0.0047", "1500"})
	rc, _, _ := newRC(t, w.fake(), output.FormatJSON)
	if _, err := Run(rc, input()); err != nil {
		t.Fatalf("a rate equal to Play's threshold is not above it, got %v", err)
	}
}

func TestRun_noReleaseInProgress_exits30_beforeAnyVitalsCall(t *testing.T) {
	for name, track := range map[string]string{
		"completed only": `{"track":"production","releases":[{"name":"1.3.0","status":"completed","versionCodes":["130"]}]}`,
		"empty track":    `{"track":"production"}`,
		"halted rollout": `{"track":"production","releases":[{"name":"1.4.0","status":"halted","userFraction":0.1,"versionCodes":["140"]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := healthy()
			w.track = track
			fake := w.fake()
			rc, stdout, _ := newRC(t, fake, output.FormatJSON)
			_, err := Run(rc, input())
			if code := exit.For(err); code != 30 {
				t.Fatalf("exit = %d (%v), want 30", code, err)
			}
			if !strings.Contains(err.Error(), "no release in progress") {
				t.Errorf("message = %q", err.Error())
			}
			if stdout.Len() != 0 {
				t.Errorf("no report expected on stdout, got %s", stdout.String())
			}
			for _, c := range fake.Calls() {
				if strings.Contains(c.Host, "playdeveloperreporting") {
					t.Errorf("no vitals call expected without a release in progress: %s %s", c.Method, c.Path)
				}
			}
		})
	}
}

func TestRun_usageErrors_exit2_offline(t *testing.T) {
	for name, mutate := range map[string]func(*Input){
		"no track":           func(in *Input) { in.Track = "" },
		"threshold above 1":  func(in *Input) { in.Thresholds = map[string]string{"crash-threshold": "1.5"} },
		"threshold not rate": func(in *Input) { in.Thresholds = map[string]string{"anr-threshold": "abc"} },
		"threshold zero":     func(in *Input) { in.Thresholds = map[string]string{"anr-threshold": "0%"} },
		"negative min users": func(in *Input) { in.MinUsers = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			fake := healthy().fake()
			rc, _, _ := newRC(t, fake, output.FormatJSON)
			in := input()
			mutate(&in)
			_, err := Run(rc, in)
			if code := exit.For(err); code != 2 {
				t.Fatalf("exit = %d (%v), want 2", code, err)
			}
			if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
				t.Errorf("a usage error must be refused before any network call")
			}
		})
	}
}

func TestParseThreshold_acceptsFractionsAndPercentages(t *testing.T) {
	for spec, want := range map[string]float64{"0.0109": 0.0109, "1.09%": 0.0109, " 0.5 % ": 0.005, "50%": 0.5} {
		got, err := ParseThreshold("crash-threshold", spec)
		if err != nil || got < want-1e-12 || got > want+1e-12 {
			t.Errorf("ParseThreshold(%q) = %v, %v; want %v", spec, got, err, want)
		}
	}
}

func TestParseThreshold_percentageEqualsItsFraction(t *testing.T) {
	for pct, frac := range map[string]string{"0.47%": "0.0047", "1.09%": "0.0109", "0.3%": "0.003", "7%": "0.07"} {
		p, perr := ParseThreshold("anr-threshold", pct)
		f, ferr := ParseThreshold("anr-threshold", frac)
		if perr != nil || ferr != nil || p != f {
			t.Errorf("ParseThreshold(%q) = %v (%v), ParseThreshold(%q) = %v (%v); want the same rate", pct, p, perr, frac, f, ferr)
		}
	}
}

func TestParseThreshold_refusesNonRates(t *testing.T) {
	for _, spec := range []string{"NaN", "nan%", "Inf", "1e-1%", "-1%", "0", "100%", "abc", ""} {
		if _, err := ParseThreshold("crash-threshold", spec); exit.For(err) != 2 {
			t.Errorf("ParseThreshold(%q) = %v, want a usage error (exit 2)", spec, err)
		}
	}
}

func TestRun_tableShowsVerdictThresholdsAndSource(t *testing.T) {
	w := healthy()
	w.anr = rows("userPerceivedAnrRate", row{"140", "0.009", "12000"})
	rc, stdout, _ := newRC(t, w.fake(), output.FormatTable)
	_, err := Run(rc, input())
	if exit.For(err) != 70 {
		t.Fatalf("exit = %d (%v), want 70", exit.For(err), err)
	}
	table := stdout.String()
	for _, want := range []string{"production", "1.4.0", "degraded", "METRIC", "VERSION_CODE", "THRESHOLD", "userPerceivedAnrRate", "0.9%", "0.47% (play)", "1.09% (play)", "2026-12-04", "12000"} {
		if !strings.Contains(table, want) {
			t.Errorf("table missing %q:\n%s", want, table)
		}
	}
}

func TestRun_vitalsPastTheAgeLimit(t *testing.T) {
	breach := healthy()
	breach.crash = rows("userPerceivedCrashRate", row{"140", "0.03", "12000"})
	cases := []struct {
		name     string
		world    world
		now      func() time.Time
		maxAge   int
		wantExit int
		wantAge  int
		stale    bool
	}{
		{"healthy at the limit", healthy(), onDay(9), 5, 0, 5, false},
		{"healthy one day past it", healthy(), onDay(10), 5, 71, 6, true},
		{"healthy within a longer limit", healthy(), onDay(10), 6, 0, 6, false},
		{"degraded stays degraded", breach, onDay(30), 5, 70, 26, false},
		{"still the previous day in California", healthy(), func() time.Time { return time.Date(2026, time.December, 10, 7, 0, 0, 0, time.UTC) }, 5, 0, 5, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, stdout, _ := newRC(t, tc.world.fake(), output.FormatJSON)
			in := input()
			in.Now, in.MaxAgeDays = tc.now, tc.maxAge
			r, err := Run(rc, in)
			if exit.For(err) != tc.wantExit {
				t.Fatalf("exit = %d (%v), want %d", exit.For(err), err, tc.wantExit)
			}
			rep := reportFrom(t, r, err, stdout)
			if got := rep.Metrics[0]; got.Window.AgeDays == nil || *got.Window.AgeDays != tc.wantAge || got.Stale != tc.stale || rep.MaxAge != tc.maxAge {
				t.Errorf("first reading = %+v, limit %d, want age %d, stale %v, limit %d", got, rep.MaxAge, tc.wantAge, tc.stale, tc.maxAge)
			}
			if tc.stale && (!strings.Contains(err.Error(), "2026-12-04") || !strings.Contains(err.Error(), "limit of 5")) {
				t.Errorf("err = %v, want the day and the limit", err)
			}
		})
	}
}

func TestAgeInDays_withoutTheZoneDatabaseEntryCountsInPacificTime(t *testing.T) {
	day := time.Date(2026, time.December, 4, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, time.December, 10, 7, 0, 0, 0, time.UTC)
	for _, zone := range []string{"America/Los_Angeles", "", "No/Such_Zone"} {
		if got := ageInDays(day, now, zone); got != 5 {
			t.Errorf("ageInDays in %q = %d, want 5", zone, got)
		}
	}
}
