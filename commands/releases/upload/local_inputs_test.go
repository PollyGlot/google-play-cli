package upload_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	return dir
}

func TestRun_badLocalInput_exit20_beforeAnyRequest(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "mapping.txt")
	unreadable := writeFakeMapping(t)
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	latin1 := writeTree(t, map[string]string{"en-US.txt": "Faster sync", "fr-FR.txt": "Corrig\xe9"})
	latin1Default := writeTree(t, map[string]string{"default.txt": "Corrig\xe9"})

	cases := []struct {
		name string
		in   upload.Input
		want string
		skip bool
	}{
		{name: "missing mapping", in: upload.Input{Mapping: missing}, want: missing},
		{name: "mapping is a directory", in: upload.Input{Mapping: t.TempDir()}, want: "not a regular file"},
		{name: "unreadable mapping", in: upload.Input{Mapping: unreadable}, want: unreadable, skip: os.Geteuid() == 0},
		{name: "locale note not UTF-8", in: upload.Input{ReleaseNotesDir: latin1}, want: filepath.Join(latin1, "fr-FR.txt")},
		{name: "default note not UTF-8", in: upload.Input{ReleaseNotesDir: latin1Default}, want: filepath.Join(latin1Default, "default.txt")},
		{name: "text note not UTF-8", in: upload.Input{ReleaseNotes: "Corrig\xe9", ReleaseNotesSet: true}, want: "--release-notes"},
	}
	for _, tc := range cases {
		for _, dryRun := range []bool{false, true} {
			name := tc.name + "/live"
			if dryRun {
				name = tc.name + "/dry-run"
			}
			t.Run(name, func(t *testing.T) {
				if tc.skip {
					t.Skip("file permissions do not bind root")
				}
				rt, transport := newUploadTransport(uploadAPI{editID: "edit-1", versionCode: 7, trackUpdateRawResp: `{"track":"internal"}`})
				rc, _ := newRC(t, transport)
				in := tc.in
				in.Package, in.Track, in.Artifacts, in.DryRun = "com.example.app", "internal", []string{writeFakeAAB(t)}, dryRun

				_, err := upload.Run(rc, in)
				if got := exit.For(err); got != 20 {
					t.Fatalf("exit = %d, want 20; err=%v", got, err)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error %q does not name %q", err, tc.want)
				}
				if touched(rt) {
					t.Errorf("a bad local input must make no request; calls=%v", apiCalls(rt))
				}
			})
		}
	}
}

func TestRun_notesDirWithoutNotes_warnsAndUploads(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
		not   string
	}{
		{name: "no usable file", files: map[string]string{"notes.md": "x"}, want: []string{"<locale>.txt", "without release notes"}, not: "Fastlane"},
		{name: "Fastlane metadata root", files: map[string]string{"en-US/changelogs/42.txt": "x", "en-US/title.txt": "x"}, want: []string{"<locale>.txt", "Fastlane", filepath.Join("en-US", "changelogs")}},
		{name: "Fastlane locale directory", files: map[string]string{"changelogs/42.txt": "x"}, want: []string{"<locale>.txt", "Fastlane", "changelogs"}},
	}
	for _, tc := range cases {
		for _, dryRun := range []bool{false, true} {
			name := tc.name + "/live"
			if dryRun {
				name = tc.name + "/dry-run"
			}
			t.Run(name, func(t *testing.T) {
				rt, transport := newUploadTransport(uploadAPI{editID: "edit-1", versionCode: 7, trackUpdateRawResp: `{"track":"internal"}`})
				rc, _ := newRC(t, transport)
				var stderr bytes.Buffer
				rc.Stderr = &stderr
				dir := writeTree(t, tc.files)

				if _, err := upload.Run(rc, upload.Input{
					Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)},
					ReleaseNotesDir: dir, DryRun: dryRun,
				}); err != nil {
					t.Fatalf("Run: %v, want the upload to proceed", err)
				}
				for _, want := range append(tc.want, "warning: ", dir) {
					if !strings.Contains(stderr.String(), want) {
						t.Errorf("stderr %q does not name %q", stderr.String(), want)
					}
				}
				if tc.not != "" && strings.Contains(stderr.String(), tc.not) {
					t.Errorf("stderr %q names %q for a directory that has nothing of it", stderr.String(), tc.not)
				}
				if touched(rt) == dryRun {
					t.Errorf("dryRun=%v, calls=%v", dryRun, apiCalls(rt))
				}
			})
		}
	}
}

func TestRun_notesDirWithNotes_noWarning(t *testing.T) {
	_, transport := newUploadTransport(uploadAPI{})
	rc, _ := newRC(t, transport)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	if _, err := upload.Run(rc, upload.Input{
		Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, DryRun: true,
		ReleaseNotesDir: writeTree(t, map[string]string{"default.txt": "Faster sync", "en-US/changelogs/42.txt": "x"}),
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(stderr.String(), "warning: ") {
		t.Errorf("stderr = %q, want no warning when a note is read", stderr.String())
	}
}

func TestRun_dryRun_reportsTheManifestVersionCode(t *testing.T) {
	dir := t.TempDir()
	m := func(code int) artifacttest.Manifest {
		return artifacttest.Manifest{Package: "com.example.app", VersionCode: code, TargetSDK: artifacttest.DefaultTargetSDK}
	}
	aab := artifacttest.AABManifest(t, dir, "app.aab", m(142))
	apk := artifacttest.APKManifest(t, dir, "app.apk", m(2100000000))
	undeclared := artifacttest.AABManifest(t, dir, "undeclared.aab", m(0))
	garbage := artifacttest.WriteFile(t, dir, "garbage.aab", []byte("not an artifact at all"))

	cases := []struct {
		name      string
		artifacts []string
		skip      bool
		want      int
		perFile   []int
		table     string
	}{
		{name: "AAB", artifacts: []string{aab}, want: 142, table: "versionCode:  142\n"},
		{name: "APK", artifacts: []string{apk}, want: 2100000000, table: "versionCode:  2100000000\n"},
		{name: "AAB with the preflight skipped", artifacts: []string{aab}, skip: true, want: 142, table: "versionCode:  142\n"},
		{name: "no versionCode declared", artifacts: []string{undeclared}, want: 0, table: "versionCode:  0\n"},
		{name: "unreadable container", artifacts: []string{garbage}, skip: true, want: 0, table: "versionCode:  0\n"},
		{name: "several", artifacts: []string{apk, aab}, want: 2100000000, perFile: []int{2100000000, 142}, table: "app.aab (bundle, versionCode 142)"},
		{name: "several, one undeclared", artifacts: []string{aab, undeclared}, want: 0, perFile: []int{142, 0}, table: "undeclared.aab (bundle)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt, transport := newUploadTransport(uploadAPI{})
			rc, _ := newRC(t, transport)
			r, err := upload.Run(rc, upload.Input{
				Package: "com.example.app", Track: "internal", Artifacts: tc.artifacts, SkipPreflight: tc.skip, DryRun: true,
			})
			if err != nil {
				t.Fatalf("Run --dry-run: %v", err)
			}
			if touched(rt) {
				t.Errorf("dry-run calls = %v, want none", apiCalls(rt))
			}
			var got struct {
				VersionCode int `json:"versionCode"`
				Artifacts   []struct {
					VersionCode int `json:"versionCode"`
				} `json:"artifacts"`
			}
			if err := json.Unmarshal(outputtest.RenderJSON(t, r), &got); err != nil {
				t.Fatalf("decode dry-run JSON: %v", err)
			}
			if got.VersionCode != tc.want {
				t.Errorf("versionCode = %d, want %d", got.VersionCode, tc.want)
			}
			if len(got.Artifacts) != len(tc.perFile) {
				t.Fatalf("artifacts = %v, want %d", got.Artifacts, len(tc.perFile))
			}
			for i, want := range tc.perFile {
				if got.Artifacts[i].VersionCode != want {
					t.Errorf("artifacts[%d].versionCode = %d, want %d", i, got.Artifacts[i].VersionCode, want)
				}
			}
			var table bytes.Buffer
			if err := r.Renderers().Table(&table); err != nil {
				t.Fatalf("Table: %v", err)
			}
			if !strings.Contains(table.String(), tc.table) {
				t.Errorf("table %q does not contain %q", table.String(), tc.table)
			}
		})
	}
}

func TestRun_missingMapping_isReportedBeforeAMissingAccount(t *testing.T) {
	rc, _ := newRC(t, testkit.NewFake())
	rc.Account = nil
	_, err := upload.Run(rc, upload.Input{
		Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, Mapping: filepath.Join(t.TempDir(), "mapping.txt"),
	})
	if got := exit.For(err); got != 20 {
		t.Errorf("exit = %d, want 20; err=%v", got, err)
	}
}
