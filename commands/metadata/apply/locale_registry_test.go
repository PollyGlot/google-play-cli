package apply_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/metadata/apply"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/listing"
)

func TestRun_unlistedLocale_warnsAndApplies(t *testing.T) {
	dir := writeTree(t, listing.Tree{
		"he-IL": ml("he-IL", "title", "T", "full", "F"),
		"iw-IL": ml("iw-IL", "title", "T", "full", "F"),
	})
	for _, tc := range []struct {
		allow []string
		want  int
	}{{nil, 1}, {[]string{"he-IL"}, 0}} {
		for _, dryRun := range []bool{true, false} {
			rc := newRC(t, newFake(t, applyRT{editID: "e", listingsBody: `{"listings":[]}`}))
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			in := apply.Input{Package: "com.x", Dir: dir, DryRun: dryRun, Confirm: !dryRun, AllowLocale: tc.allow}
			if _, err := apply.Run(rc, in); err != nil {
				t.Fatalf("allow=%v dryRun=%v: Run: %v", tc.allow, dryRun, err)
			}
			if got := strings.Count(stderr.String(), `the listed code is "iw-IL"`); got != tc.want {
				t.Errorf("allow=%v dryRun=%v: %d warning(s), want %d; stderr:\n%s", tc.allow, dryRun, got, tc.want, stderr.String())
			}
		}
	}
}
