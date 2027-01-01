package upload_test

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

const productionCompletedAndRolling = `{"track":"production","releases":[` +
	`{"name":"1.3.0","status":"completed","versionCodes":["130"]},` +
	`{"name":"1.4.0","status":"inProgress","versionCodes":["140"],"userFraction":0.1}]}`

func TestRun_confirmationNamesWhatTheUploadSupersedes(t *testing.T) {
	cases := []struct {
		name string
		in   upload.Input
		want string
	}{
		{"draft", upload.Input{}, "superseded versionCode 140, versionCode 130 keeps serving every user)"},
		{"staged", upload.Input{StagedFraction: 0.05, StagedFractionSet: true, Confirm: true}, "superseded versionCode 140, versionCode 130 keeps serving the users this rollout does not reach)"},
		{"complete", upload.Input{Complete: true, Confirm: true}, "superseded versionCode 130, 140)"},
		{"complete, one code retained", upload.Input{Complete: true, Confirm: true, RetainVersionCodes: []int{130}}, "retained 130, superseded versionCode 140)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt, tr := newUploadTransport(uploadAPI{editID: "edit-sup", versionCode: 150, trackGetResp: productionCompletedAndRolling})
			rc, _ := newRC(t, tr)
			var stderr bytes.Buffer
			rc.Stderr = &stderr
			tc.in.Package, tc.in.Track, tc.in.Artifacts = "com.example.app", "production", []string{writeFakeAAB(t)}
			tc.in.SkipPreflight = true
			if _, err := upload.Run(rc, tc.in); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.want)
			}
			for _, c := range rt.Calls() {
				if c.Method == http.MethodPut && strings.Contains(c.Path, "/tracks/") && ((strings.Contains(string(c.Body), "130") && len(tc.in.RetainVersionCodes) == 0) || strings.Contains(string(c.Body), "140")) {
					t.Errorf("tracks.update body = %s, want the new release alone", c.Body)
				}
			}
		})
	}
}

func TestRun_confirmationNamesASupersededDraftWithoutVersionCode(t *testing.T) {
	_, tr := newUploadTransport(uploadAPI{editID: "edit-sup", versionCode: 150, trackGetResp: `{"track":"internal","releases":[{"name":"1.5.0","status":"draft"}]}`})
	rc, _ := newRC(t, tr)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, SkipPreflight: true}); err != nil {
		t.Fatal(err)
	}
	if want := `superseded draft release "1.5.0" (no versionCode)`; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestRun_trackReadFails_404GoesOnAndAnythingElseStopsBeforeTheUpload(t *testing.T) {
	for status, wantUpload := range map[int]bool{http.StatusNotFound: true, http.StatusForbidden: false} {
		rt, tr := newUploadTransport(uploadAPI{editID: "edit-read", versionCode: 150, trackGetStatus: status})
		rc, _ := newRC(t, tr)
		_, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, SkipPreflight: true})
		if (err == nil) != wantUpload {
			t.Errorf("read %d: err = %v (exit %d), want success %v", status, err, exit.For(err), wantUpload)
		}
		uploaded := slices.ContainsFunc(apiCalls(rt), func(c string) bool { return strings.Contains(c, "/bundles") })
		if uploaded != wantUpload {
			t.Errorf("read %d: uploaded = %v, want %v; calls %v", status, uploaded, wantUpload, apiCalls(rt))
		}
	}
}
