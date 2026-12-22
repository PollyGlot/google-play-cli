package promote_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/promote"
)

func TestRun_notesDir_warnsOnlyForUnlistedLocales(t *testing.T) {
	for file, want := range map[string]string{
		"he-IL.txt":   `locale "he-IL" is not on Google's list`,
		"iw-IL.txt":   "",
		"xy-ZZ.txt":   "",
		"default.txt": "",
	} {
		rc, _ := newRC(t, newPromoteFake(promoteAPI{}))
		var stderr bytes.Buffer
		rc.Stderr = &stderr

		in := promote.Input{Package: "com.example.app", FromTrack: "beta", ToTrack: "alpha", ReleaseNotesDir: notesDirWith(t, file), DryRun: true}
		if _, err := promote.Run(rc, in); err != nil {
			t.Fatalf("%s: Run: %v", file, err)
		}
		if got := strings.Contains(stderr.String(), "Google's list"); got != (want != "") || !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: stderr = %q, want %q", file, stderr.String(), want)
		}
	}
}
