package upload_test

import (
	"bytes"
	"debug/elf"
	"slices"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

func bundleWith4KBLib(t *testing.T) string {
	t.Helper()
	return artifacttest.Zip(t, t.TempDir(), "app.aab", map[string][]byte{
		"BundleConfig.pb":                   {},
		"base/manifest/AndroidManifest.xml": artifacttest.ProtoManifestOf(artifacttest.Manifest{Package: "com.example.app", TargetSDK: artifacttest.DefaultTargetSDK}),
		"base/lib/arm64-v8a/libgame.so":     artifacttest.SharedLib(elf.ELFCLASS64, 4096),
	})
}

func TestRun_pageSize_strictPreflightRefusesBeforeAnyEdit(t *testing.T) {
	rt, transport := newUploadTransport(uploadAPI{})
	rc, _ := newRC(t, transport)

	_, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{bundleWith4KBLib(t)}, StrictPreflight: true})
	if d := exit.Classify(err); d.ExitCode != 20 || d.Code != exit.CodeNativeLibNot16KBAligned {
		t.Fatalf("Classify = %d/%s, want 20/%s; err=%v", d.ExitCode, d.Code, exit.CodeNativeLibNot16KBAligned, err)
	}
	if !strings.Contains(err.Error(), "base/lib/arm64-v8a/libgame.so (arm64-v8a)") {
		t.Errorf("refusal %q does not name the library and its ABI", err)
	}
	if touched(rt) {
		t.Errorf("a refused artifact must open no Edit; calls=%v", apiCalls(rt))
	}
}

func TestRun_pageSize_warnsAndUploads(t *testing.T) {
	rt, transport := newUploadTransport(uploadAPI{
		editID:             "edit-16k",
		versionCode:        13,
		trackUpdateRawResp: `{"track":"internal","releases":[{"name":"13","status":"completed","versionCodes":["13"]}]}`,
	})
	rc, _ := newRC(t, transport)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{bundleWith4KBLib(t)}}); err != nil {
		t.Fatalf("Run: %v, want a warning, not a refusal", err)
	}
	if want := "PUT /upload/androidpublisher/v3/applications/com.example.app/edits/edit-16k/bundles"; !slices.Contains(apiCalls(rt), want) {
		t.Errorf("calls = %v, want the bundle upload %q after a warning", apiCalls(rt), want)
	}
	if !strings.Contains(stderr.String(), "warning: [NATIVE_LIB_NOT_16KB_ALIGNED]") {
		t.Errorf("stderr %q does not carry the coded warning", stderr.String())
	}
}

func TestRun_pageSize_dryRunShowsTheFinding(t *testing.T) {
	rt, transport := newUploadTransport(uploadAPI{})
	rc, _ := newRC(t, transport)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	if _, err := upload.Run(rc, upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{bundleWith4KBLib(t)}, DryRun: true}); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if touched(rt) {
		t.Errorf("dry-run must make no network call; calls=%v", apiCalls(rt))
	}
	if !strings.Contains(stderr.String(), "NATIVE_LIB_NOT_16KB_ALIGNED") {
		t.Errorf("dry-run stderr %q does not show the finding", stderr.String())
	}
}
