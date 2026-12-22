package list

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const summaries = `{"releases":[{"releaseName":"1.2.0","releaseLifecycleState":"RELEASE_LIFECYCLE_STATE_IN_REVIEW","track":"production","activeArtifacts":[{"versionCode":120}]},{"releaseName":"1.1.0","releaseLifecycleState":"RELEASE_LIFECYCLE_STATE_PUBLISHED","track":"production","activeArtifacts":[{"versionCode":110},{"versionCode":111}]}],"futureField":{"preserve":true}}`

func newRC(t *testing.T, status int, body string) (*kernel.RunContext, *testkit.Fake) {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	fake := testkit.NewFake(testkit.Any(status, body))
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc, fake
}

func render(t *testing.T, r output.Renderable, f output.Format) string {
	t.Helper()
	var b bytes.Buffer
	if err := output.Render(&b, f, r.Renderers()); err != nil {
		t.Fatalf("render %s: %v", f, err)
	}
	return b.String()
}

func TestRun_reviewAndPublishedReleases(t *testing.T) {
	rc, fake := newRC(t, http.StatusOK, summaries)
	r, err := Run(rc, Input{Package: "com.example.app", Track: "production"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	calls := fake.Calls()
	if len(calls) != 1 {
		t.Fatalf("calls = %d, want one Edit-less GET", len(calls))
	}
	if c := calls[0]; c.Method != http.MethodGet || c.URL != "https://androidpublisher.googleapis.com/androidpublisher/v3/applications/com.example.app/tracks/production/releases" {
		t.Errorf("call = %s %s", c.Method, c.URL)
	}
	if fake.Wrote() {
		t.Fatal("read must not create or discard an Edit")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(render(t, r, output.FormatJSON))); err != nil {
		t.Fatal(err)
	}
	if compact.String() != summaries {
		t.Errorf("JSON changed upstream payload: %s", compact.String())
	}
	for _, f := range []output.Format{output.FormatTable, output.FormatMarkdown} {
		text := render(t, r, f)
		for _, want := range []struct{ name, state, codes string }{
			{"1.2.0", "RELEASE_LIFECYCLE_STATE_IN_REVIEW", "120"},
			{"1.1.0", "RELEASE_LIFECYCLE_STATE_PUBLISHED", "110,111"},
		} {
			line := rowFor(text, want.name)
			if !strings.Contains(line, want.state) || !strings.Contains(line, want.codes) || !strings.Contains(line, "production") {
				t.Errorf("%s row for %s = %q, want %s, production, %s", f, want.name, line, want.state, want.codes)
			}
		}
	}
}

func rowFor(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, name) {
			return line
		}
	}
	return ""
}

func TestRun_customColumnsAndFormFactorTrack(t *testing.T) {
	rc, fake := newRC(t, http.StatusOK, summaries)
	r, err := Run(rc, Input{Package: "com.example.app", Track: "wear:production", Columns: "state,name"})
	if err != nil {
		t.Fatal(err)
	}
	c := fake.Calls()[0]
	if c.URL != "https://androidpublisher.googleapis.com/androidpublisher/v3/applications/com.example.app/tracks/wear:production/releases" {
		t.Errorf("URL = %s", c.URL)
	}
	text := render(t, r, output.FormatTable)
	if !strings.HasPrefix(text, "LIFECYCLE_STATE") || strings.Contains(text, "VERSION_CODES") {
		t.Errorf("columns not respected: %s", text)
	}
}

func TestRun_emptyAndFutureStates(t *testing.T) {
	for _, body := range []string{`{}`, `{"releases":[]}`, `{"releases":[{"releaseName":"future","releaseLifecycleState":"FUTURE_STATE"}]}`} {
		t.Run(body, func(t *testing.T) {
			rc, _ := newRC(t, http.StatusOK, body)
			r, err := Run(rc, Input{Package: "com.example.app", Track: "production"})
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, []byte(render(t, r, output.FormatJSON))); err != nil {
				t.Fatal(err)
			}
			if compact.String() != body {
				t.Errorf("JSON = %s, want upstream %s", compact.String(), body)
			}
			table := strings.TrimSpace(render(t, r, output.FormatTable))
			if !strings.HasPrefix(table, "NAME") {
				t.Errorf("table lost its header: %q", table)
			}
			rows := strings.Count(table, "\n")
			if future := strings.Contains(body, "FUTURE_STATE"); future != (rows == 1) || future && !strings.Contains(rowFor(table, "future"), "FUTURE_STATE") {
				t.Errorf("table rows = %d for %s: %q", rows, body, table)
			}
			if md := render(t, r, output.FormatMarkdown); strings.Contains(body, "FUTURE_STATE") && !strings.Contains(md, "FUTURE_STATE") {
				t.Errorf("markdown lost future state: %s", md)
			}
		})
	}
}

func TestRun_invalidInputsDoNotAuthenticate(t *testing.T) {
	for _, in := range []Input{{Package: "com.example.app"}, {Track: "production"}, {Package: "com.example.app", Track: "production", Columns: "typo"}} {
		rc, fake := newRC(t, http.StatusOK, summaries)
		_, err := Run(rc, in)
		assertExit(t, err, 2)
		if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
			t.Fatal("invalid input made an HTTP request")
		}
	}
}

func TestRun_upstreamErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		code   int
	}{
		{"denied", 403, `{"error":{"code":403,"message":"permission denied"}}`, 11},
		{"not found", 404, `{"error":{"code":404,"message":"not found"}}`, 30},
		{"server", 503, `{"error":{"code":503,"message":"unavailable"}}`, 40},
		{"malformed", 200, `{"releases":`, 30},
		{"wrong type", 200, `{"releases":"wrong"}`, 30},
		{"empty body", 200, ``, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc, fake := newRC(t, tc.status, tc.body)
			_, err := Run(rc, Input{Package: "com.example.app", Track: "production"})
			assertExit(t, err, tc.code)
			if fake.Wrote() {
				t.Fatal("error handling wrote to Google Play")
			}
		})
	}
}

func assertExit(t *testing.T, err error, want int) {
	t.Helper()
	var coder interface{ ExitCode() int }
	if !errors.As(err, &coder) || coder.ExitCode() != want {
		t.Fatalf("want exit %d, got %v", want, err)
	}
}
