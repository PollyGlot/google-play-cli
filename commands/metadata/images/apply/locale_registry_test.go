package imagesapply_test

import (
	"bytes"
	"strings"
	"testing"

	imagesapply "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/apply"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/imagetree"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestRun_unlistedLocale_warnsWhenInScope(t *testing.T) {
	icon := map[images.Type][][]byte{images.Icon: {testkit.PNG(512, 512)}}
	dir := t.TempDir()
	if err := imagetree.Write(dir, imagetree.Tree{"en-US": icon, "nb-NO": icon}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, tc := range []struct {
		locales []string
		want    int
	}{{nil, 1}, {[]string{"nb-NO"}, 1}, {[]string{"en-US"}, 0}} {
		rc := newRC(t, newFake(t, applyRT{editID: "e", liveBody: `{"images":[]}`}))
		var stderr bytes.Buffer
		rc.Stderr = &stderr

		if _, err := imagesapply.Run(rc, imagesapply.Input{Package: "com.x", Dir: dir, DryRun: true, Locales: tc.locales}); err != nil {
			t.Fatalf("--locale %v: Run: %v", tc.locales, err)
		}
		if got := strings.Count(stderr.String(), `the listed code is "no-NO"`); got != tc.want {
			t.Errorf("--locale %v: %d warning(s), want %d; stderr:\n%s", tc.locales, got, tc.want, stderr.String())
		}
	}
}
