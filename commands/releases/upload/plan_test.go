package upload_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
)

func planInput(t *testing.T) upload.Input {
	t.Helper()
	return upload.Input{
		Package: "com.example.app", Track: "production", Plan: true, StagedFraction: 0.05, StagedFractionSet: true,
		Artifacts: []string{artifacttest.AAB(t, t.TempDir(), "app.aab", "com.example.app")},
	}
}

func TestRun_plan_readsTheTrackAndUploadsNothing(t *testing.T) {
	rt, tr := newUploadTransport(uploadAPI{editID: "edit-plan", trackGetResp: productionCompletedAndRolling})
	rc, _ := newRC(t, tr)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	in := planInput(t)
	in.ReleaseName = "1.5.0"
	payload, err := upload.Run(rc, in)
	if err != nil {
		t.Fatalf("Run --plan without --confirm: %v", err)
	}
	const edits = "/androidpublisher/v3/applications/com.example.app/edits"
	if got, want := apiCalls(rt), []string{"POST " + edits, "GET " + edits + "/edit-plan/tracks/production", "DELETE " + edits + "/edit-plan"}; !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want a read-only Edit %v", got, want)
	}
	if strings.Contains(stderr.String(), "✓") || !strings.Contains(stderr.String(), "nothing was sent") {
		t.Errorf("stderr = %q, want a plan note and no ✓ line", stderr.String())
	}
	var table, js bytes.Buffer
	if err := output.Render(&table, output.FormatTable, payload.Renderers()); err != nil {
		t.Fatal(err)
	}
	if want := "superseded: 1.4.0 [versionCodes 140], inProgress\nserving:    1.3.0 [versionCodes 130], completed\n"; !strings.HasSuffix(table.String(), want) {
		t.Errorf("table =\n%s\nwant it to end with\n%s", table.String(), want)
	}
	if err := output.Render(&js, output.FormatJSON, payload.Renderers()); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Plan    bool `json:"plan"`
		Release struct {
			Name         string
			Status       string
			UserFraction float64
			VersionCodes []string
		} `json:"release"`
		Superseded   []struct{ Name string } `json:"superseded"`
		KeepsServing []struct{ Name string } `json:"keepsServing"`
	}
	if err := json.Unmarshal(js.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Plan || got.Release.Name != "1.5.0" || got.Release.Status != "inProgress" || got.Release.UserFraction != 0.05 ||
		slices.Contains(got.Release.VersionCodes, "0") || len(got.Superseded) != 1 || len(got.KeepsServing) != 1 {
		t.Errorf("plan JSON = %s", js.String())
	}
}

func TestRun_plan_agreesWithTheLiveRun(t *testing.T) {
	in := planInput(t)
	_, tr := newUploadTransport(uploadAPI{editID: "edit-plan", trackGetResp: productionCompletedAndRolling})
	rc, _ := newRC(t, tr)
	payload, err := upload.Run(rc, in)
	if err != nil {
		t.Fatal(err)
	}
	plan := payload.(upload.Payload).Result.Upload

	in.Plan, in.Confirm = false, true
	rt, tr := newUploadTransport(uploadAPI{editID: "edit-live", versionCode: 150, trackGetResp: productionCompletedAndRolling})
	rc, _ = newRC(t, tr)
	payload, err = upload.Run(rc, in)
	if err != nil {
		t.Fatal(err)
	}
	live := payload.(upload.Payload).Result.Displaced
	if plan.Superseded[0].Name != live.Superseded[0].Name || plan.KeepsServing[0].Name != live.KeepsServing[0].Name {
		t.Errorf("plan = %+v, live = %+v", plan.Displaced, live)
	}
	var sent struct {
		Releases []struct {
			Status       string
			UserFraction float64
		}
	}
	if err := json.Unmarshal(trackUpdateReq(rt), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Releases) != 1 || sent.Releases[0].Status != plan.Release.Status || sent.Releases[0].UserFraction != plan.Release.UserFraction {
		t.Errorf("sent = %+v, plan = %+v", sent.Releases, plan.Release)
	}
}

func TestRun_plan_refusals(t *testing.T) {
	notes := t.TempDir()
	if err := os.WriteFile(filepath.Join(notes, "en-US.txt"), []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		change   func(*upload.Input)
		api      uploadAPI
		wantExit int
		wantMsg  string
		offline  bool
	}{
		{"with --dry-run", func(in *upload.Input) { in.DryRun = true }, uploadAPI{}, 2, "mutually exclusive", true},
		{"wrong package", func(in *upload.Input) { in.Package = "com.example.other" }, uploadAPI{}, 20, "com.example.app", true},
		{"missing mapping", func(in *upload.Input) { in.Mapping = filepath.Join(notes, "none.txt") }, uploadAPI{}, 20, "none.txt", true},
		{"unreadable notes", func(in *upload.Input) { in.ReleaseNotesDir = notes }, uploadAPI{}, 20, "en-US.txt", false},
		{"missing artifact", func(in *upload.Input) { in.Artifacts = []string{"absent.aab"}; in.SkipPreflight = true }, uploadAPI{}, 20, "absent.aab", false},
		{"missing track", func(in *upload.Input) { in.Track = "qa-team" }, uploadAPI{editID: "e", trackGetStatus: http.StatusNotFound}, 30, "gplay tracks create qa-team", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt, tr := newUploadTransport(tc.api)
			rc, _ := newRC(t, tr)
			in := planInput(t)
			tc.change(&in)
			_, err := upload.Run(rc, in)
			if exit.For(err) != tc.wantExit || err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("err = %v (exit %d), want exit %d mentioning %q", err, exit.For(err), tc.wantExit, tc.wantMsg)
			}
			if tc.offline && touched(rt) {
				t.Errorf("calls = %v, want none", apiCalls(rt))
			}
		})
	}
}

func TestRun_plan_unreadableVersionCodeKeepsTheReleaseName(t *testing.T) {
	for name, want := range map[string]string{
		"1.5.0": "1.5.0 [versionCode unknown], completed",
		"":      "versionCode unknown, completed",
	} {
		_, tr := newUploadTransport(uploadAPI{editID: "edit-plan", trackGetResp: `{"track":"internal","releases":[]}`})
		rc, _ := newRC(t, tr)
		payload, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, SkipPreflight: true, ReleaseName: name, Plan: true})
		if err != nil {
			t.Fatal(err)
		}
		var table bytes.Buffer
		if err := output.Render(&table, output.FormatTable, payload.Renderers()); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(table.String(), want) {
			t.Errorf("table = %q, want %q", table.String(), want)
		}
	}
}
