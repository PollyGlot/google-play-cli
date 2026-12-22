package errorscmd

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func lastCall(t *testing.T, fake *testkit.Fake) testkit.Call {
	t.Helper()
	calls := fake.Calls()
	if len(calls) == 0 {
		t.Fatal("no API call recorded")
	}
	return calls[len(calls)-1]
}

func saJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, err := json.Marshal(map[string]any{
		"type": "service_account", "project_id": "p",
		"private_key": string(pemBytes), "client_email": "ci@p.iam.gserviceaccount.com",
		"token_uri": "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func newRC(t *testing.T, body string) (*kernel.RunContext, *testkit.Fake, *bytes.Buffer) {
	t.Helper()
	return newFakeRC(t, testkit.NewFake(testkit.Any(http.StatusOK, body)))
}

func newFakeRC(t *testing.T, fake *testkit.Fake) (*kernel.RunContext, *testkit.Fake, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(saJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})
	var stderr bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}, Stderr: &stderr}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	rc.Scope = token.ReportingScope
	return rc, fake, &stderr
}

func TestRunCounts_queriesErrorCountSet(t *testing.T) {
	rc, fake, _ := newRC(t, `{"rows":[{"startTime":{"year":2026,"month":6,"day":1},"metrics":[{"metric":"errorReportCount","decimalValue":{"value":"5"}}]}]}`)
	if _, err := runCounts(rc, countsInput{Package: "com.example.app"}); err != nil {
		t.Fatalf("runCounts: %v", err)
	}
	if last := lastCall(t, fake); last.Method != http.MethodPost || !strings.HasSuffix(last.URL, "/apps/com.example.app/errorCountMetricSet:query") {
		t.Errorf("counts call = %s %s", last.Method, last.URL)
	}
}

func TestRunCounts_byCountry_rejectedFriendly(t *testing.T) {
	rc, _, _ := newRC(t, `{}`)
	_, err := runCounts(rc, countsInput{Package: "com.example.app", By: "country"})
	if err == nil {
		t.Fatal("--by country must be rejected for errors counts")
	}
	var coder interface{ ExitCode() int }
	if !errorsAs(err, &coder) || coder.ExitCode() != 2 {
		t.Fatalf("want exit 2, got %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, `"country"`) {
		t.Errorf("error should name the user's --by token: %q", msg)
	}
	if strings.Contains(msg, "countryCode") {
		t.Errorf("error must not leak the internal API dimension name: %q", msg)
	}
	if !strings.Contains(msg, "device") || !strings.Contains(msg, "versionCode") {
		t.Errorf("error should list the set's valid --by choices: %q", msg)
	}
}

func TestRunCounts_byDevice_isAccepted(t *testing.T) {
	rc, fake, _ := newRC(t, `{"rows":[]}`)
	if _, err := runCounts(rc, countsInput{Package: "com.example.app", By: "device"}); err != nil {
		t.Fatalf("--by device should be accepted for errors counts: %v", err)
	}
	if last := lastCall(t, fake); !strings.Contains(last.URL, "errorCountMetricSet:query") {
		t.Errorf("expected a query call, got %q", last.URL)
	}
}

func errorsAs(err error, target *interface{ ExitCode() int }) bool {
	if c, ok := err.(interface{ ExitCode() int }); ok {
		*target = c
		return true
	}
	return false
}

func TestRunIssues_searchesAndWarnsAboutMappings(t *testing.T) {
	body := `{"errorIssues":[{"type":"CRASH","cause":"NullPointerException","location":"A.b","errorReportCount":"7","distinctUsers":"5","lastErrorReportTime":"2026-06-15T10:00:00Z"}]}`
	rc, fake, stderr := newRC(t, body)
	r, err := runIssues(rc, issuesInput{Package: "com.example.app"})
	if err != nil {
		t.Fatalf("runIssues: %v", err)
	}
	if last := lastCall(t, fake); last.Method != http.MethodGet || !strings.Contains(last.URL, "/errorIssues:search") {
		t.Errorf("issues call = %s %s", last.Method, last.URL)
	}
	p := r.(issuesPayload)
	if len(p.Issues) != 1 || p.Issues[0].Cause != "NullPointerException" {
		t.Errorf("issues = %+v", p.Issues)
	}
	if !strings.Contains(stderr.String(), "gplay releases mappings upload") {
		t.Errorf("issues with frames must note mappings (#250); stderr = %q", stderr.String())
	}
}

func TestRunIssues_emptyWarnsNotZero(t *testing.T) {
	rc, _, stderr := newRC(t, `{"errorIssues":[]}`)
	if _, err := runIssues(rc, issuesInput{Package: "com.example.app"}); err != nil {
		t.Fatalf("runIssues: %v", err)
	}
	if !strings.Contains(stderr.String(), "not the same as zero") {
		t.Errorf("empty issues must warn; stderr = %q", stderr.String())
	}
}

func TestRunReports_searchesAndKeepsFrames(t *testing.T) {
	body := `{"errorReports":[{"type":"CRASH","eventTime":"2026-06-15T09:00:00Z","reportText":"java.lang.NullPointerException\n\tat a.b.c(Unknown Source)","appVersion":{"versionCode":"123"},"osVersion":{"apiLevel":"31"},"deviceModel":{"marketingName":"Pixel 7"}}]}`
	rc, fake, stderr := newRC(t, body)
	r, err := runReports(rc, reportsInput{Package: "com.example.app"})
	if err != nil {
		t.Fatalf("runReports: %v", err)
	}
	if last := lastCall(t, fake); last.Method != http.MethodGet || !strings.Contains(last.URL, "/errorReports:search") {
		t.Errorf("reports call = %s %s", last.Method, last.URL)
	}
	p := r.(reportsPayload)
	if len(p.Reports) != 1 || p.Reports[0].AppVersion != "123" || p.Reports[0].Device != "Pixel 7" {
		t.Errorf("reports = %+v", p.Reports)
	}

	var buf bytes.Buffer
	if err := p.Renderers().Table(&buf); err != nil {
		t.Fatalf("table: %v", err)
	}
	if !strings.Contains(buf.String(), "NullPointerException") {
		t.Errorf("report table lost the frame: %s", buf.String())
	}
	if !strings.Contains(stderr.String(), "gplay releases mappings upload") {
		t.Errorf("reports must note mappings (#250); stderr = %q", stderr.String())
	}
}

func TestRunIssues_sampleReports_sendsTheLimitOnlyWhenAsked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		n     int
		query string
	}{
		{"unset", 0, ""},
		{"one", 1, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc, fake, _ := newRC(t, `{"errorIssues":[]}`)
			if _, err := runIssues(rc, issuesInput{Package: "com.example.app", Since: "7d", SampleReports: tc.n}); err != nil {
				t.Fatalf("runIssues: %v", err)
			}
			q, err := url.ParseQuery(lastCall(t, fake).Query)
			if err != nil {
				t.Fatalf("parse query: %v", err)
			}
			if _, sent := q["sampleErrorReportLimit"]; sent != (tc.query != "") || q.Get("sampleErrorReportLimit") != tc.query {
				t.Errorf("sampleErrorReportLimit = %q (sent %v), want %q", q.Get("sampleErrorReportLimit"), sent, tc.query)
			}
		})
	}
}

func TestRunIssues_sampleReportsOutOfRange_isUsageErrorBeforeAnyCall(t *testing.T) {
	for _, n := range []int{-1, 2} {
		rc, fake, _ := newRC(t, `{"errorIssues":[]}`)
		_, err := runIssues(rc, issuesInput{Package: "com.example.app", SampleReports: n})
		var coder interface{ ExitCode() int }
		if !errorsAs(err, &coder) || coder.ExitCode() != 2 {
			t.Fatalf("--sample-reports %d: want exit 2, got %v", n, err)
		}
		if calls := fake.Calls(); len(calls) != 0 {
			t.Errorf("--sample-reports %d: refused input reached the API: %+v", n, calls)
		}
	}
}

func TestRunCounts_sendsReportTypeAndPrintsItsColumn(t *testing.T) {
	rc, fake, _ := newRC(t, `{"rows":[{"startTime":{"year":2026,"month":6,"day":1},"dimensions":[{"dimension":"reportType","stringValue":"CRASH"}],"metrics":[{"metric":"errorReportCount","decimalValue":{"value":"5"}}]}]}`)
	r, err := runCounts(rc, countsInput{Package: "com.example.app"})
	if err != nil {
		t.Fatalf("runCounts: %v", err)
	}
	var body struct {
		Dimensions []string `json:"dimensions"`
	}
	if err := json.Unmarshal(lastCall(t, fake).Body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Dimensions) != 1 || body.Dimensions[0] != "reportType" {
		t.Errorf("dimensions = %v, want [reportType]", body.Dimensions)
	}
	var buf bytes.Buffer
	if err := r.Renderers().Table(&buf); err != nil {
		t.Fatalf("table: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(buf.String()), "\n"); len(lines) != 2 || !strings.Contains(lines[0], "REPORTTYPE") || !strings.Contains(lines[1], "CRASH") {
		t.Errorf("table must print a REPORTTYPE column and one row per reportType:\n%s", buf.String())
	}
}
