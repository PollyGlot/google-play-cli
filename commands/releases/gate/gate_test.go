package gate_test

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

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/gate"
	"github.com/PollyGlot/google-play-cli/v2/commands/vitals/healthcmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/config"
	"github.com/PollyGlot/google-play-cli/v2/internal/config/configtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/editpin"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const (
	pkg = "com.example.app"

	freshness = `{"freshnessInfo":{"freshnesses":[` +
		`{"aggregationPeriod":"DAILY","latestEndTime":{"year":2026,"month":12,"day":5,"timeZone":{"id":"America/Los_Angeles"}}}]}}`
)

func rolling(fraction float64) string {
	return fmt.Sprintf(`{"track":"production","releases":[`+
		`{"name":"1.3.0","status":"completed","versionCodes":["130"]},`+
		`{"name":"1.4.0","status":"inProgress","userFraction":%v,"versionCodes":["140"]}]}`, fraction)
}

func rows(metric, rate, users string, codes ...string) string {
	if len(codes) == 0 {
		codes = []string{"140"}
	}
	out := make([]string, len(codes))
	for i, code := range codes {
		out[i] = fmt.Sprintf(`{"startTime":{"year":2026,"month":12,"day":4,"timeZone":{"id":"America/Los_Angeles"}},"aggregationPeriod":"DAILY",`+
			`"dimensions":[{"dimension":"versionCode","int64Value":%q}],`+
			`"metrics":[{"metric":%q,"decimalValue":{"value":%q}},{"metric":"distinctUsers","decimalValue":{"value":%q}}]}`, code, metric, rate, users)
	}
	return `{"rows":[` + strings.Join(out, ",") + `]}`
}

type play struct {
	tracks []string
	gets   int
	crash  string
	anr    string
	fail   testkit.Responder
}

func healthy(track string) *play {
	return &play{
		tracks: []string{track},
		crash:  rows("userPerceivedCrashRate", "0.002", "12000"),
		anr:    rows("userPerceivedAnrRate", "0.001", "12000"),
	}
}

func degraded(track string) *play {
	p := healthy(track)
	p.crash = rows("userPerceivedCrashRate", "0.03", "12000")
	return p
}

func thin(track string) *play {
	p := healthy(track)
	p.crash = rows("userPerceivedCrashRate", "0.002", "40")
	return p
}

func (p *play) current() string {
	i := min(p.gets, len(p.tracks)-1)
	return p.tracks[i]
}

func (p *play) fake() *testkit.Fake {
	return testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		if p.fail != nil {
			if status, body, ok := p.fail(c); ok {
				return status, body, true
			}
		}
		switch {
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			return http.StatusOK, `{"id":"edit-1","expiryTimeSeconds":"1700000000"}`, true
		case c.Method == http.MethodDelete && strings.Contains(c.Path, "/edits/"):
			return http.StatusNoContent, "", true
		case c.Method == http.MethodGet && strings.Contains(c.Path, "/tracks/"):
			body := p.current()
			p.gets++
			return http.StatusOK, body, true
		case c.Method == http.MethodPut && strings.Contains(c.Path, "/tracks/"):
			p.tracks = []string{string(c.Body)}
			p.gets = 0
			return http.StatusOK, string(c.Body), true
		case strings.HasSuffix(c.Path, ":commit"):
			return http.StatusOK, `{"id":"edit-1"}`, true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "MetricSet"):
			return http.StatusOK, freshness, true
		case strings.HasSuffix(c.Path, "crashRateMetricSet:query"):
			return http.StatusOK, p.crash, true
		case strings.HasSuffix(c.Path, "anrRateMetricSet:query"):
			return http.StatusOK, p.anr, true
		}
		return 0, "", false
	})
}

func newRC(t *testing.T, fake *testkit.Fake) (*kernel.RunContext, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})
	var stdout bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &stdout}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc, &stdout
}

func onDay(day int) func() time.Time {
	return func() time.Time { return time.Date(2026, time.December, day, 18, 0, 0, 0, time.UTC) }
}

func input(steps string) gate.Input {
	return gate.Input{
		Health:  healthcmd.Input{Package: pkg, Track: "production", MinUsers: healthcmd.DefaultMinUsers, MaxAgeDays: healthcmd.DefaultMaxAgeDays, Now: onDay(6)},
		Steps:   strings.Split(steps, ","),
		Confirm: true,
	}
}

type document struct {
	DryRun   bool `json:"dryRun"`
	Steps    []float64
	Decision struct {
		Action string  `json:"action"`
		From   float64 `json:"fromUserFraction"`
		To     float64 `json:"toUserFraction"`
	} `json:"decision"`
	Health struct {
		Verdict string `json:"verdict"`
	} `json:"health"`
	Plan *struct {
		Status       string  `json:"status"`
		UserFraction float64 `json:"userFraction"`
	} `json:"plan"`
	Result *struct {
		Status       string  `json:"status"`
		UserFraction float64 `json:"userFraction"`
	} `json:"result"`
	Requires  []string `json:"requires"`
	HaltState string   `json:"haltState"`
	Error     *struct {
		Code      string `json:"code"`
		ExitCode  int    `json:"exitCode"`
		Retryable bool   `json:"retryable"`
		Operation string `json:"operation"`
		Message   string `json:"message"`
	} `json:"error"`
}

func run(t *testing.T, p *play, in gate.Input) (*testkit.Fake, document, error) {
	t.Helper()
	fake := p.fake()
	rc, stdout := newRC(t, fake)
	r, err := gate.Run(rc, in)
	if r != nil {
		if rerr := output.Render(stdout, output.FormatJSON, r.Renderers()); rerr != nil {
			t.Fatalf("render: %v", rerr)
		}
	}
	var doc document
	if stdout.Len() > 0 {
		if jerr := json.Unmarshal(stdout.Bytes(), &doc); jerr != nil {
			t.Fatalf("stdout is not the gate document (%v):\n%s", jerr, stdout.String())
		}
	}
	return fake, doc, err
}

func writes(f *testkit.Fake) []string {
	var out []string
	for _, c := range f.Calls() {
		if c.Method == http.MethodPut || c.Method == http.MethodPatch || strings.HasSuffix(c.Path, ":commit") {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

func committed(f *testkit.Fake) bool {
	for _, c := range f.Calls() {
		if c.Method == http.MethodPost && strings.HasSuffix(c.Path, ":commit") {
			return true
		}
	}
	return false
}

func trackUpdate(t *testing.T, f *testkit.Fake) map[string]any {
	t.Helper()
	for _, c := range f.Calls() {
		if c.Method != http.MethodPut || !strings.Contains(c.Path, "/tracks/") {
			continue
		}
		var body struct {
			Releases []map[string]any `json:"releases"`
		}
		if err := json.Unmarshal(c.Body, &body); err != nil {
			t.Fatalf("tracks.update body: %v", err)
		}
		for _, r := range body.Releases {
			if codes, _ := r["versionCodes"].([]any); len(codes) == 1 && codes[0] == "140" {
				return r
			}
		}
		t.Fatalf("tracks.update carries no release 140: %s", c.Body)
	}
	t.Fatalf("no tracks.update sent; calls %v", f.Calls())
	return nil
}

func assertExit(t *testing.T, err error, want int) {
	t.Helper()
	if got := exit.For(err); got != want {
		t.Fatalf("exit = %d (%v), want %d", got, err, want)
	}
}

func TestRun_healthy_advancesToTheNextStepAboveTheLiveFraction(t *testing.T) {
	cases := []struct {
		name string
		live float64
		want float64
	}{
		{"on a step", 0.05, 0.2},
		{"between two steps", 0.1, 0.2},
		{"below the first step", 0.005, 0.01},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake, doc, err := run(t, healthy(rolling(tc.live)), input("1,5,20,50,100"))
			assertExit(t, err, 0)
			rel := trackUpdate(t, fake)
			if rel["status"] != "inProgress" || rel["userFraction"] != tc.want {
				t.Errorf("tracks.update release = %v, want inProgress at %v", rel, tc.want)
			}
			if len(writes(fake)) != 2 {
				t.Errorf("writes = %v, want one tracks.update and one commit", writes(fake))
			}
			if doc.Decision.Action != "advance" || doc.Decision.From != tc.live || doc.Decision.To != tc.want {
				t.Errorf("decision = %+v, want advance %v -> %v", doc.Decision, tc.live, tc.want)
			}
			if doc.Result == nil || doc.Result.UserFraction != tc.want {
				t.Errorf("result = %+v, want the write at %v", doc.Result, tc.want)
			}
		})
	}
}

func TestRun_healthy_lastStepCompletesTheRollout(t *testing.T) {
	fake, doc, err := run(t, healthy(rolling(0.5)), input("1,5,20,50,100"))
	assertExit(t, err, 0)
	rel := trackUpdate(t, fake)
	if _, has := rel["userFraction"]; rel["status"] != "completed" || has {
		t.Errorf("tracks.update release = %v, want completed with no userFraction", rel)
	}
	if doc.Decision.Action != "complete" || doc.Result == nil || doc.Result.Status != "completed" {
		t.Errorf("document = %+v, want a completed result", doc)
	}
}

func TestRun_healthy_aStepJustBelow100AdvancesWithoutCompleting(t *testing.T) {
	fake, doc, err := run(t, healthy(rolling(0.05)), input("5,99.99999995"))
	assertExit(t, err, 0)
	rel := trackUpdate(t, fake)
	if f, _ := rel["userFraction"].(float64); rel["status"] != "inProgress" || f >= 1 || f < 0.999999999 {
		t.Errorf("tracks.update release = %v, want inProgress just below 1", rel)
	}
	if doc.Decision.Action != "advance" {
		t.Errorf("decision = %+v, want advance", doc.Decision)
	}
}

func TestRun_healthy_justBelow100_completesOnA100Step(t *testing.T) {
	_, doc, err := run(t, healthy(rolling(0.9999999995)), input("5,100"))
	assertExit(t, err, 0)
	if doc.Decision.Action != "complete" {
		t.Errorf("decision = %+v, want complete: the 100%% step stays reachable", doc.Decision)
	}
}

func TestRun_healthyAtTheTopOfALadderBelow100_holdsAndWritesNothing(t *testing.T) {
	for _, live := range []float64{0.5, 0.7} {
		fake, doc, err := run(t, healthy(rolling(live)), input("1,5,20,50"))
		assertExit(t, err, 0)
		if w := writes(fake); len(w) != 0 {
			t.Errorf("live %v: writes = %v, want none", live, w)
		}
		if doc.Decision.Action != "hold" || doc.Result != nil || doc.Plan != nil {
			t.Errorf("live %v: document = %+v, want a hold with no transition", live, doc)
		}
	}
}

func TestRun_degraded_haltsKeepingTheFractionAndExits70(t *testing.T) {
	fake, doc, err := run(t, degraded(rolling(0.2)), input("1,5,20,50,100"))
	assertExit(t, err, 70)
	rel := trackUpdate(t, fake)
	if rel["status"] != "halted" || rel["userFraction"] != 0.2 {
		t.Errorf("tracks.update release = %v, want halted at 0.2", rel)
	}
	if !committed(fake) {
		t.Errorf("writes = %v, want the halt committed", writes(fake))
	}
	if doc.Decision.Action != "halt" || doc.Health.Verdict != "degraded" || doc.Result == nil || doc.Result.Status != "halted" {
		t.Errorf("document = %+v, want the halt result on stdout before the exit", doc)
	}
	if doc.HaltState != "applied" || doc.Error != nil {
		t.Errorf("haltState = %q, error = %+v, want applied and no error", doc.HaltState, doc.Error)
	}
}

func failOn(status int, match func(c testkit.Call) bool) testkit.Responder {
	return func(c testkit.Call) (int, string, bool) {
		if !match(c) {
			return 0, "", false
		}
		return status, fmt.Sprintf(`{"error":{"code":%d,"message":"simulated failure"}}`, status), true
	}
}

func onCommit(c testkit.Call) bool { return strings.HasSuffix(c.Path, ":commit") }

func onTrackUpdate(c testkit.Call) bool { return c.Method == http.MethodPut }

func onSecondEditInsert() func(testkit.Call) bool {
	inserts := 0
	return func(c testkit.Call) bool {
		if c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits") {
			inserts++
			return inserts == 2
		}
		return false
	}
}

func TestRun_degraded_failedHaltStillReportsTheVerdictWithTheExitOfTheFailure(t *testing.T) {
	const served = "still served at userFraction 20%"
	cases := []struct {
		name      string
		tracks    []string
		fail      testkit.Responder
		exit      int
		code      string
		retryable bool
		haltState string
		says      string
		neverSays string
	}{
		{"the write Edit cannot be opened", nil, failOn(503, onSecondEditInsert()), 40, "UPSTREAM_UNAVAILABLE", true, "not_applied", served, "unknown"},
		{"tracks.update fails before the commit", nil, failOn(503, onTrackUpdate), 40, "UPSTREAM_UNAVAILABLE", true, "not_applied", served, "unknown"},
		{"the commit is rejected", nil, failOn(400, onCommit), 30, "INVALID_ARGUMENT", false, "not_applied", served, "unknown"},
		{"the commit fails after it was sent", nil, failOn(503, onCommit), 40, "COMMIT_OUTCOME_UNKNOWN", false, "unknown", "may still be served at userFraction 20%", "not applied"},
		{"the release moved since the verdict", []string{rolling(0.2), strings.Replace(rolling(0.2), `"inProgress"`, `"halted"`, 1)}, nil, 60, "STATE_CONFLICT", false, "not_applied", "changed between the verdict and the write", "still served"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := degraded(rolling(0.2))
			p.fail = tc.fail
			if tc.tracks != nil {
				p.tracks = tc.tracks
			}
			_, doc, err := run(t, p, input("1,5,20,50,100"))
			assertExit(t, err, tc.exit)
			if doc.Decision.Action != "halt" || doc.Health.Verdict != "degraded" || doc.Result != nil {
				t.Errorf("document = %+v, want the degraded verdict and the halt decision with no result", doc)
			}
			if doc.HaltState != tc.haltState {
				t.Errorf("haltState = %q, want %q", doc.HaltState, tc.haltState)
			}
			if doc.Error == nil {
				t.Fatalf("document has no error, want the failure beside the verdict")
			}
			if doc.Error.Code != tc.code || doc.Error.ExitCode != tc.exit || doc.Error.Retryable != tc.retryable || doc.Error.Message != err.Error() {
				t.Errorf("error = %+v, want %s exit %d retryable %v and the stderr message", *doc.Error, tc.code, tc.exit, tc.retryable)
			}
			for _, want := range []string{"release 1.4.0 (versionCodes 140) on track production is degraded", "userPerceivedCrashRate 3% over the 1.09% threshold", tc.says} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("message %q lacks %q", err, want)
				}
			}
			if strings.Contains(err.Error(), tc.neverSays) {
				t.Errorf("message %q must not say %q", err, tc.neverSays)
			}
		})
	}
}

func TestRun_degraded_failedHaltInTableSaysSoOnTheDecisionLine(t *testing.T) {
	for want, fail := range map[string]testkit.Responder{
		", NOT applied: the halt failed\n":                       failOn(503, onTrackUpdate),
		", outcome UNKNOWN: check the live state of the track\n": failOn(503, onCommit),
	} {
		p := degraded(rolling(0.2))
		p.fail = fail
		rc, stdout := newRC(t, p.fake())
		rc.Format = output.FormatTable
		_, err := gate.Run(rc, input("1,5,20,50,100"))
		assertExit(t, err, 40)
		if !strings.Contains(stdout.String(), "decision:   halt at 20%") || !strings.Contains(stdout.String(), want) {
			t.Errorf("table lacks the failed halt %q:\n%s", want, stdout.String())
		}
	}
}

func TestRun_healthy_failedAdvanceLeavesStdoutToTheErrorEnvelope(t *testing.T) {
	p := healthy(rolling(0.05))
	p.fail = failOn(503, onTrackUpdate)
	rc, stdout := newRC(t, p.fake())
	_, err := gate.Run(rc, input("1,5,20,50,100"))
	assertExit(t, err, 40)
	if stdout.Len() != 0 {
		t.Errorf("stdout = %s, want nothing before the error envelope", stdout.String())
	}
}

func TestRun_insufficientData_holdsWritesNothingAndExits71(t *testing.T) {
	fake, doc, err := run(t, thin(rolling(0.05)), input("1,5,20,50,100"))
	assertExit(t, err, 71)
	if w := writes(fake); len(w) != 0 {
		t.Errorf("writes = %v, want none", w)
	}
	if doc.Decision.Action != "hold" || doc.Health.Verdict != "insufficient_data" {
		t.Errorf("document = %+v, want a hold on insufficient data", doc)
	}
}

func TestRun_rerunOnTheStateItLeft_writesNothing(t *testing.T) {
	cases := []struct {
		name      string
		world     *play
		steps     string
		firstExit int
		rerunExit int
	}{
		{"advance to the top of a capped ladder", healthy(rolling(0.05)), "5,20", 0, 0},
		{"complete", healthy(rolling(0.5)), "1,5,20,50,100", 0, 30},
		{"halt", degraded(rolling(0.2)), "1,5,20,50,100", 70, 30},
		{"hold on insufficient data", thin(rolling(0.05)), "1,5,20,50,100", 71, 71},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := run(t, tc.world, input(tc.steps))
			assertExit(t, err, tc.firstExit)
			fake, _, err := run(t, tc.world, input(tc.steps))
			assertExit(t, err, tc.rerunExit)
			if w := writes(fake); len(w) != 0 {
				t.Errorf("re-run writes = %v, want none", w)
			}
		})
	}
}

func TestRun_dryRun_readsAndPlansButOpensNoMutatingEdit(t *testing.T) {
	cases := []struct {
		name       string
		world      *play
		wantExit   int
		wantAction string
		wantStatus string
	}{
		{"advance", healthy(rolling(0.05)), 0, "advance", "inProgress"},
		{"complete", healthy(rolling(0.5)), 0, "complete", "completed"},
		{"halt", degraded(rolling(0.2)), 70, "halt", "halted"},
		{"hold", thin(rolling(0.05)), 71, "hold", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := input("1,5,20,50,100")
			in.Confirm = false
			in.DryRun = true
			fake, doc, err := run(t, tc.world, in)
			assertExit(t, err, tc.wantExit)
			for _, c := range fake.Calls() {
				if c.Method == http.MethodPut || c.Method == http.MethodPatch || strings.HasSuffix(c.Path, ":commit") {
					t.Errorf("dry run sent %s %s", c.Method, c.Path)
				}
			}
			if !doc.DryRun || doc.Decision.Action != tc.wantAction || doc.Result != nil {
				t.Errorf("document = %+v, want a dry-run %s with no result", doc, tc.wantAction)
			}
			if tc.wantStatus != "" && (doc.Plan == nil || doc.Plan.Status != tc.wantStatus) {
				t.Errorf("plan = %+v, want status %s", doc.Plan, tc.wantStatus)
			}
			if len(doc.Requires) != 1 || doc.Requires[0] != "confirm" {
				t.Errorf("requires = %v, want [confirm] on production", doc.Requires)
			}
		})
	}
}

func TestRun_productionWithoutConfirm_exits3BeforeAnyCall(t *testing.T) {
	for _, track := range []string{"production", "wear:production", "automotive:production", "tv:production"} {
		t.Run(track, func(t *testing.T) {
			in := input("1,5,20,50,100")
			in.Confirm = false
			in.Health.Track = track
			fake, _, err := run(t, healthy(strings.Replace(rolling(0.05), "production", track, 1)), in)
			assertExit(t, err, 3)
			if !strings.Contains(err.Error(), "on "+track+" requires --confirm") {
				t.Errorf("err = %q, want it to name %s", err, track)
			}
			if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
				t.Errorf("calls = %v, want none", fake.Calls())
			}
		})
	}
}

func TestRun_formFactorProductionDryRun_requiresConfirm(t *testing.T) {
	in := input("1,5,20,50,100")
	in.Confirm = false
	in.DryRun = true
	in.Health.Track = "wear:production"
	_, doc, err := run(t, healthy(strings.Replace(rolling(0.05), "production", "wear:production", 1)), in)
	assertExit(t, err, 0)
	if len(doc.Requires) != 1 || doc.Requires[0] != "confirm" {
		t.Errorf("requires = %v, want [confirm] on wear:production", doc.Requires)
	}
}

func TestRun_otherTrack_advancesWithoutConfirm(t *testing.T) {
	for _, track := range []string{"beta", "wear:beta"} {
		t.Run(track, func(t *testing.T) {
			in := input("1,5,20,50,100")
			in.Confirm = false
			in.Health.Track = track
			fake, doc, err := run(t, healthy(strings.Replace(rolling(0.05), "production", track, 1)), in)
			assertExit(t, err, 0)
			if rel := trackUpdate(t, fake); rel["userFraction"] != 0.2 {
				t.Errorf("tracks.update release = %v, want 0.2", rel)
			}
			if len(doc.Requires) != 0 {
				t.Errorf("requires = %v, want none on %s", doc.Requires, track)
			}
		})
	}
}

func TestRun_releaseMovedBetweenVerdictAndWrite_writesNothingAndExits60(t *testing.T) {
	halted := strings.Replace(rolling(0.05), `"inProgress"`, `"halted"`, 1)
	p := healthy(rolling(0.05))
	p.tracks = []string{rolling(0.05), halted}
	fake, _, err := run(t, p, input("1,5,20,50,100"))
	assertExit(t, err, 60)
	if w := writes(fake); len(w) != 0 {
		t.Errorf("writes = %v, want none", w)
	}
}

func TestRun_releaseChangedByHandBetweenVerdictAndWrite_writesNothingAndExits60(t *testing.T) {
	judged := `{"track":"production","releases":[{"name":"1.4.0","status":"inProgress","userFraction":0.05,"versionCodes":["140","141"]}]}`
	cases := []struct {
		name   string
		now    string
		judged string
	}{
		{"fraction moved", strings.Replace(judged, "0.05", "0.1", 1), ""},
		{"versionCodes changed", strings.Replace(judged, `"141"`, `"142"`, 1), ""},
		{"renamed", strings.Replace(judged, `"1.4.0"`, `"1.4.1"`, 1), ""},
		{"replaced", strings.Replace(judged, `["140","141"]`, `["150"]`, 1), ""},
		{"unnamed then named", strings.Replace(judged, `"name":"1.4.0",`, `"name":"1.4.1",`, 1), strings.Replace(judged, `"name":"1.4.0",`, "", 1)},
	}
	for _, tc := range cases {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dryRun=%v", tc.name, dryRun), func(t *testing.T) {
				before := judged
				if tc.judged != "" {
					before = tc.judged
				}
				p := healthy(before)
				p.tracks = []string{before, tc.now}
				p.crash = rows("userPerceivedCrashRate", "0.002", "12000", "140", "141")
				p.anr = rows("userPerceivedAnrRate", "0.001", "12000", "140", "141")
				in := input("1,5,20,50,100")
				in.DryRun = dryRun
				fake, _, err := run(t, p, in)
				assertExit(t, err, 60)
				if w := writes(fake); len(w) != 0 {
					t.Errorf("writes = %v, want none", w)
				}
			})
		}
	}
}

func TestRun_pinnedEdit_isRefusedBeforeAnyCall(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		fake := healthy(rolling(0.05)).fake()
		rc, _ := newRC(t, fake)
		fsys := configtest.NewMemFS("/repo", "/home")
		if err := editpin.Write(fsys, "/repo/.gplay", pkg, "edit-pinned"); err != nil {
			t.Fatal(err)
		}
		rc.FS = fsys
		rc.Resolved = &config.Resolved{ProjectSharedPath: "/repo/.gplay/config.json"}
		in := input("1,5,20,50,100")
		in.DryRun = dryRun
		_, err := gate.Run(rc, in)
		if got := exit.For(err); got != 60 {
			t.Errorf("dry run %v: exit = %d (%v), want 60", dryRun, got, err)
		}
		if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
			t.Errorf("dry run %v: calls = %v, want none", dryRun, fake.Calls())
		}
	}
}

func TestParseSteps_refusesALadderItCannotClimb(t *testing.T) {
	for _, steps := range []string{"", "0,5", "5,5", "20,5", "5,101", "-1", "NaN", "Inf", "five"} {
		in := input(steps)
		if steps == "" {
			in.Steps = nil
		}
		fake, _, err := run(t, healthy(rolling(0.05)), in)
		if got := exit.For(err); got != 2 {
			t.Errorf("--steps %q: exit %d (%v), want 2", steps, got, err)
		}
		if len(fake.Calls()) != 0 {
			t.Errorf("--steps %q: calls %v, want none", steps, fake.Calls())
		}
	}
}

func TestParseSteps_acceptsPercentSignsAndFractionalPercentages(t *testing.T) {
	l, err := gate.ParseSteps([]string{"0.5%", " 5 ", "100%"})
	if err != nil {
		t.Fatalf("ParseSteps: %v", err)
	}
	if len(l) != 3 || l[0] != 0.005 || l[1] != 0.05 || l[2] != 1 {
		t.Errorf("ladder = %v, want [0.005 0.05 1]", l)
	}
}

func TestRender_table_printsTheVerdictTheDecisionAndTheTransition(t *testing.T) {
	in := input("1,5,20,50,100")
	in.DryRun = true
	fake := healthy(rolling(0.05)).fake()
	rc, _ := newRC(t, fake)
	r, err := gate.Run(rc, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var table bytes.Buffer
	if err := output.Render(&table, output.FormatTable, r.Renderers()); err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		"release 1.4.0 (versionCodes 140) at userFraction 5%: healthy",
		"decision:   advance from 5% to 20% (healthy: the next step above the live userFraction is 20%; steps 1%, 5%, 20%, 50%, 100%), dry run: nothing written\n",
		"target:     1.4.0 [versionCodes 140], inProgress, userFraction 0.05\n",
		"becomes:    inProgress, userFraction 0.2\n",
	} {
		if !strings.Contains(table.String(), want) {
			t.Errorf("table missing %q:\n%s", want, table.String())
		}
	}
}

func TestRun_staleVitals_holdAHealthyReleaseAndStillHaltADegradedOne(t *testing.T) {
	in := input("1,5,20,50,100")
	in.Health.Now = onDay(20)

	fake, doc, err := run(t, healthy(rolling(0.05)), in)
	assertExit(t, err, 71)
	if doc.Decision.Action != "hold" || len(writes(fake)) != 0 {
		t.Errorf("healthy on stale vitals: action %q, writes %v, want a hold that writes nothing", doc.Decision.Action, writes(fake))
	}

	_, doc, err = run(t, degraded(rolling(0.05)), in)
	assertExit(t, err, 70)
	if doc.HaltState != "applied" {
		t.Errorf("degraded on stale vitals: haltState %q, want applied", doc.HaltState)
	}
}

func TestRun_lastStepDate_advancesOnlyOnALaterVitalsDay(t *testing.T) {
	cases := []struct {
		name       string
		date       string
		play       *play
		wantExit   int
		wantAction string
	}{
		{"step taken the day before the vitals day", "2026-12-03", healthy(rolling(0.05)), 0, "advance"},
		{"step taken on the vitals day", "2026-12-04", healthy(rolling(0.05)), 71, "hold"},
		{"step taken after it", "2026-12-05", healthy(rolling(0.05)), 71, "hold"},
		{"completing is held too", "2026-12-04", healthy(rolling(0.5)), 71, "hold"},
		{"degraded halts whatever the date", "2026-12-05", degraded(rolling(0.05)), 70, "halt"},
		{"the top of a capped ladder is not proven healthy either", "2026-12-04", healthy(rolling(0.9)), 71, "hold"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := input("5,20,50,100")
			if strings.Contains(tc.name, "capped") {
				in = input("5,20,50")
			}
			in.LastStepDate, in.LastStepDateSet = tc.date, true
			fake, doc, err := run(t, tc.play, in)
			if exit.For(err) != tc.wantExit || doc.Decision.Action != tc.wantAction {
				t.Fatalf("exit %d, action %q (%v), want exit %d, action %q", exit.For(err), doc.Decision.Action, err, tc.wantExit, tc.wantAction)
			}
			if tc.wantAction == "hold" && len(writes(fake)) != 0 {
				t.Errorf("writes = %v, want none", writes(fake))
			}
			if tc.wantExit == 71 && (!strings.Contains(err.Error(), "2026-12-04") || !strings.Contains(err.Error(), tc.date)) {
				t.Errorf("err = %v, want the vitals day and the step", err)
			}
		})
	}
}

func TestRun_lastStepDate_bothRatesMustBeLater(t *testing.T) {
	p := healthy(rolling(0.05))
	p.fail = func(c testkit.Call) (int, string, bool) {
		if c.Method == http.MethodGet && strings.HasSuffix(c.Path, "anrRateMetricSet") {
			return http.StatusOK, strings.Replace(freshness, `"day":5`, `"day":4`, 1), true
		}
		return 0, "", false
	}
	in := input("5,20")
	in.LastStepDate, in.LastStepDateSet = "2026-12-03", true
	_, doc, err := run(t, p, in)
	assertExit(t, err, 71)
	if doc.Decision.Action != "hold" {
		t.Errorf("action = %q, want hold: the ANR rate was read on the day of the step", doc.Decision.Action)
	}
}

func TestRun_secondRunOnTheSameVitalsDayHolds(t *testing.T) {
	p := healthy(rolling(0.05))
	_, doc, err := run(t, p, input("5,20,50,100"))
	assertExit(t, err, 0)
	if doc.Decision.Action != "advance" {
		t.Fatalf("first run: action = %q, want advance", doc.Decision.Action)
	}
	in := input("5,20,50,100")
	in.LastStepDate, in.LastStepDateSet = "2026-12-06", true
	fake, doc, err := run(t, p, in)
	assertExit(t, err, 71)
	if doc.Decision.Action != "hold" || doc.Decision.From != 0.2 || len(writes(fake)) != 0 {
		t.Errorf("second run: %+v, writes %v, want a hold at 0.2 that writes nothing", doc.Decision, writes(fake))
	}
}

func TestRun_lastStepDate_malformedExits2BeforeAnyCall(t *testing.T) {
	for _, date := range []string{"", "yesterday", "2026-13-01", "20/12/2026", "2026-12-20T00:00:00Z"} {
		in := input("5,20")
		in.LastStepDate, in.LastStepDateSet = date, true
		fake, _, err := run(t, healthy(rolling(0.05)), in)
		assertExit(t, err, 2)
		if len(fake.Calls()) != 0 {
			t.Errorf("%q: calls = %v, want none", date, fake.Calls())
		}
	}
}
