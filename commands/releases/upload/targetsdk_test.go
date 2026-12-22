package upload_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

const belowEveryRequirement = 30

var targetSDKContainers = []struct {
	ext   string
	build func(t *testing.T, dir, name string, m artifacttest.Manifest) string
}{
	{"aab", artifacttest.AABManifest},
	{"apk", artifacttest.APKManifest},
}

func TestRun_targetSDK_belowTheRequirementWarnsAndUploads(t *testing.T) {
	for _, c := range targetSDKContainers {
		t.Run(c.ext, func(t *testing.T) {
			p := c.build(t, t.TempDir(), "app."+c.ext, artifacttest.Manifest{Package: "com.example.app", TargetSDK: belowEveryRequirement})
			rt, transport := newUploadTransport(uploadAPI{
				editID:             "edit-warn",
				versionCode:        11,
				trackUpdateRawResp: `{"track":"internal","releases":[{"name":"11","status":"completed","versionCodes":["11"]}]}`,
			})
			rc, _ := newRC(t, transport)
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{p}}); err != nil {
				t.Fatalf("Run: %v, want a warning, not a refusal", err)
			}
			if !touched(rt) {
				t.Error("the upload must proceed after a warning")
			}
			for _, want := range []string{"warning: [TARGET_SDK_BELOW_REQUIREMENT]", "targetSdkVersion 30", "phone and tablet"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr %q does not name %q", stderr.String(), want)
				}
			}
		})
	}
}

func TestRun_targetSDK_strictPreflightRefusesBeforeAnyEdit(t *testing.T) {
	for _, c := range targetSDKContainers {
		t.Run(c.ext, func(t *testing.T) {
			p := c.build(t, t.TempDir(), "app."+c.ext, artifacttest.Manifest{Package: "com.example.app", TargetSDK: belowEveryRequirement})
			rt, transport := newUploadTransport(uploadAPI{})
			rc, _ := newRC(t, transport)

			_, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{p}, StrictPreflight: true})
			if d := exit.Classify(err); d.ExitCode != 20 || d.Code != exit.CodeTargetSDKBelowRequirement {
				t.Fatalf("Classify = %d/%s, want 20/%s; err=%v", d.ExitCode, d.Code, exit.CodeTargetSDKBelowRequirement, err)
			}
			if touched(rt) {
				t.Errorf("a refused artifact must open no Edit; calls=%v", apiCalls(rt))
			}
		})
	}
}

func TestRun_targetSDK_aboveTheRequirementIsSilent(t *testing.T) {
	for _, c := range targetSDKContainers {
		t.Run(c.ext, func(t *testing.T) {
			p := c.build(t, t.TempDir(), "app."+c.ext, artifacttest.Manifest{Package: "com.example.app", TargetSDK: artifacttest.DefaultTargetSDK})
			_, transport := newUploadTransport(uploadAPI{
				editID:             "edit-at",
				versionCode:        12,
				trackUpdateRawResp: `{"track":"internal","releases":[{"name":"12","status":"completed","versionCodes":["12"]}]}`,
			})
			rc, _ := newRC(t, transport)
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{p}, StrictPreflight: true}); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if strings.Contains(stderr.String(), "preflight") {
				t.Errorf("stderr %q, want the preflight silent on a compliant artifact", stderr.String())
			}
		})
	}
}

func TestRun_targetSDK_dryRunShowsTheFinding(t *testing.T) {
	p := artifacttest.AABManifest(t, t.TempDir(), "app.aab", artifacttest.Manifest{Package: "com.example.app", TargetSDK: belowEveryRequirement})
	rt, transport := newUploadTransport(uploadAPI{})
	rc, _ := newRC(t, transport)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{p}, DryRun: true}); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if touched(rt) {
		t.Errorf("dry-run must make no network call; calls=%v", apiCalls(rt))
	}
	if !strings.Contains(stderr.String(), "TARGET_SDK_BELOW_REQUIREMENT") {
		t.Errorf("dry-run stderr %q does not show the finding", stderr.String())
	}
}

func TestRun_targetSDK_skipAndStrictPreflightContradict(t *testing.T) {
	rt, transport := newUploadTransport(uploadAPI{})
	rc, _ := newRC(t, transport)

	_, err := upload.Run(rc, upload.Input{
		Package:         "com.example.app",
		Track:           "internal",
		Artifacts:       []string{writeFakeAAB(t)},
		SkipPreflight:   true,
		StrictPreflight: true,
	})
	if got := exit.For(err); got != 2 {
		t.Fatalf("exit = %d, want 2; err=%v", got, err)
	}
	if touched(rt) {
		t.Errorf("a usage error must make no network call; calls=%v", apiCalls(rt))
	}
}
