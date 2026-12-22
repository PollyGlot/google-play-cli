package next_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	nextcmd "github.com/PollyGlot/google-play-cli/v2/commands/releases/version-code/next"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/config"
	"github.com/PollyGlot/google-play-cli/v2/internal/config/configtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/editpin"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const pkg = "com.example.app"

type play struct {
	tracks  string
	bundles string
	apks    string
}

func newFake(p play) *testkit.Fake {
	return testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		switch {
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			return http.StatusOK, `{"id":"edit-ro","expiryTimeSeconds":"1700000000"}`, true
		case c.Method == http.MethodDelete && strings.Contains(c.Path, "/edits/"):
			return http.StatusNoContent, "", true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "/tracks"):
			return http.StatusOK, p.tracks, true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "/bundles"):
			return http.StatusOK, p.bundles, true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "/apks"):
			return http.StatusOK, p.apks, true
		}
		return 0, "", false
	})
}

func newRC(t *testing.T, rt http.RoundTripper) *kernel.RunContext {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc
}

func apiCalls(f *testkit.Fake) string {
	var out []string
	for _, c := range f.Calls() {
		out = append(out, c.Method+" "+c.Path)
	}
	return strings.Join(out, "|")
}

func run(t *testing.T, p play) (nextcmd.Result, *testkit.Fake) {
	t.Helper()
	fake := newFake(p)
	r, err := nextcmd.Run(newRC(t, fake), nextcmd.Input{Package: pkg})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return r.(nextcmd.Result), fake
}

func render(t *testing.T, view func(io.Writer) error) string {
	t.Helper()
	var buf bytes.Buffer
	if err := view(&buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestRun_noUpload_yieldsOne_insideDiscardedReadOnlyEdit(t *testing.T) {
	r, fake := run(t, play{tracks: `{"kind":"androidpublisher#tracksListResponse","tracks":[{"track":"production","releases":[]}]}`, bundles: `{}`, apks: `{}`})
	want := "POST /androidpublisher/v3/applications/com.example.app/edits" +
		"|GET /androidpublisher/v3/applications/com.example.app/edits/edit-ro/tracks" +
		"|GET /androidpublisher/v3/applications/com.example.app/edits/edit-ro/bundles" +
		"|GET /androidpublisher/v3/applications/com.example.app/edits/edit-ro/apks" +
		"|DELETE /androidpublisher/v3/applications/com.example.app/edits/edit-ro"
	if got := apiCalls(fake); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}
	if got := render(t, r.Renderers().Table); got != "1\n" {
		t.Errorf("default view = %q, want the bare integer 1", got)
	}
	if got, want := render(t, r.Renderers().JSON), "{\n  \"package\": \"com.example.app\",\n  \"nextVersionCode\": 1\n}\n"; got != want {
		t.Errorf("json = %s, want %s", got, want)
	}
}

func TestRun_highestOnlyInHaltedReleaseOfClosedTrack_counts(t *testing.T) {
	r, _ := run(t, play{
		tracks: `{"tracks":[
			{"track":"production","releases":[{"name":"1.0","status":"completed","versionCodes":["10"]}]},
			{"track":"qa-team","releases":[{"name":"1.3 & <rc>","status":"halted","versionCodes":["12","40"]}]}]}`,
		bundles: `{"bundles":[{"versionCode":12,"sha256":"b12"}]}`,
		apks:    `{"apks":[{"versionCode":10,"binary":{"sha256":"a10"}}]}`,
	})
	if r.NextVersionCode != 41 || r.HighestVersionCode != 40 {
		t.Fatalf("next/highest = %d/%d, want 41/40", r.NextVersionCode, r.HighestVersionCode)
	}
	if want := (nextcmd.Source{Kind: nextcmd.KindTrack, Track: "qa-team", Release: "1.3 & <rc>"}); r.FoundIn == nil || *r.FoundIn != want {
		t.Errorf("foundIn = %+v, want %+v", r.FoundIn, want)
	}
	got := render(t, r.Renderers().JSON)
	if !strings.Contains(got, `"foundIn": {
    "kind": "track",
    "track": "qa-team",
    "release": "1.3 & <rc>"
  }`) {
		t.Errorf("json foundIn not as documented (or HTML-escaped): %s", got)
	}
}

func TestRun_highestUploadedOnNoTrack_counts(t *testing.T) {
	cases := []struct {
		name string
		p    play
		kind string
	}{
		{"bundle", play{
			tracks:  `{"tracks":[{"track":"internal","releases":[{"name":"7","status":"completed","versionCodes":["7"]}]}]}`,
			bundles: `{"bundles":[{"versionCode":7,"sha256":"b7"},{"versionCode":9,"sha256":"b9"}]}`,
			apks:    `{}`,
		}, nextcmd.KindBundle},
		{"apk", play{
			tracks:  `{"tracks":[]}`,
			bundles: `{"bundles":[{"versionCode":7,"sha256":"b7"}]}`,
			apks:    `{"apks":[{"versionCode":9,"binary":{"sha256":"a9"}}]}`,
		}, nextcmd.KindApk},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := run(t, tc.p)
			if r.NextVersionCode != 10 {
				t.Errorf("next = %d, want 10", r.NextVersionCode)
			}
			if r.FoundIn == nil || *r.FoundIn != (nextcmd.Source{Kind: tc.kind}) {
				t.Errorf("foundIn = %+v, want kind %s only", r.FoundIn, tc.kind)
			}
		})
	}
}

func TestRun_tieNamesTrackReleaseBeforeBundleBeforeApk(t *testing.T) {
	r, _ := run(t, play{
		tracks:  `{"tracks":[{"track":"beta","releases":[{"name":"2.0","versionCodes":["20"]}]}]}`,
		bundles: `{"bundles":[{"versionCode":20,"sha256":"b20"}]}`,
		apks:    `{"apks":[{"versionCode":20,"binary":{"sha256":"a20"}}]}`,
	})
	if want := (nextcmd.Source{Kind: nextcmd.KindTrack, Track: "beta", Release: "2.0"}); r.FoundIn == nil || *r.FoundIn != want {
		t.Errorf("foundIn = %+v, want %+v", r.FoundIn, want)
	}
}

func TestRun_pinnedExplicitEdit_isHonoured(t *testing.T) {
	fake := newFake(play{
		tracks:  `{"tracks":[{"track":"production","releases":[{"versionCodes":["5"]}]}]}`,
		bundles: `{"bundles":[{"versionCode":5,"sha256":"b5"},{"versionCode":6,"sha256":"staged-in-pin"}]}`,
		apks:    `{}`,
	})
	rc := newRC(t, fake)
	fsys := configtest.NewMemFS("/repo", "/home")
	if err := editpin.Write(fsys, "/repo/.gplay", pkg, "edit-pinned"); err != nil {
		t.Fatalf("editpin.Write: %v", err)
	}
	rc.FS = fsys
	rc.Resolved = &config.Resolved{ProjectSharedPath: "/repo/.gplay/config.json"}
	r, err := nextcmd.Run(rc, nextcmd.Input{Package: pkg})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := "GET /androidpublisher/v3/applications/com.example.app/edits/edit-pinned/tracks" +
		"|GET /androidpublisher/v3/applications/com.example.app/edits/edit-pinned/bundles" +
		"|GET /androidpublisher/v3/applications/com.example.app/edits/edit-pinned/apks"
	if got := apiCalls(fake); got != want {
		t.Errorf("calls = %s, want %s (pinned Edit reused, never inserted or discarded)", got, want)
	}
	if res := r.(nextcmd.Result); res.NextVersionCode != 7 {
		t.Errorf("next = %d, want 7: the bundle staged in the pinned Edit counts", res.NextVersionCode)
	}
}

func TestRun_nonIntegerTrackVersionCode_failsNotSkipped(t *testing.T) {
	fake := newFake(play{tracks: `{"tracks":[{"track":"beta","releases":[{"versionCodes":["x9"]}]}]}`, bundles: `{}`, apks: `{}`})
	_, err := nextcmd.Run(newRC(t, fake), nextcmd.Input{Package: pkg})
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() == 0 {
		t.Fatalf("err = %v, want an API decode failure with a non-zero exit code", err)
	}
	if !strings.Contains(err.Error(), `"x9"`) {
		t.Errorf("err = %v, want it to quote the bad versionCode", err)
	}
}

func TestRun_noPackage_exit2_noNetwork(t *testing.T) {
	fake := newFake(play{})
	_, err := nextcmd.Run(newRC(t, fake), nextcmd.Input{})
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() != 2 {
		t.Errorf("err = %v, want exit 2", err)
	}
	if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
		t.Errorf("must not reach the network; calls=%s", apiCalls(fake))
	}
}
