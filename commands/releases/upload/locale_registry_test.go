package upload_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
)

func TestRun_notesDir_warnsOnlyForUnlistedLocales(t *testing.T) {
	for file, want := range map[string]string{
		"he-IL.txt":   `locale "he-IL" is not on Google's list`,
		"iw-IL.txt":   "",
		"xy-ZZ.txt":   "",
		"default.txt": "",
	} {
		_, transport := newUploadTransport(uploadAPI{})
		rc, _ := newRC(t, transport)
		var stderr bytes.Buffer
		rc.Stderr = &stderr

		in := upload.Input{Package: "com.example.app", Track: "internal", Artifacts: []string{writeFakeAAB(t)}, ReleaseNotesDir: notesDirWith(t, file), DryRun: true}
		if _, err := upload.Run(rc, in); err != nil {
			t.Fatalf("%s: Run: %v", file, err)
		}
		if got := strings.Contains(stderr.String(), "Google's list"); got != (want != "") || !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: stderr = %q, want %q", file, stderr.String(), want)
		}
	}
}
