package imagesvalidate_test

import (
	"bytes"
	"strings"
	"testing"

	imagesvalidate "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/validate"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/imagetree"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestRun_unlistedLocale_warnsAndPasses(t *testing.T) {
	icon := map[images.Type][][]byte{images.Icon: {testkit.PNG(512, 512)}}
	dir := writeTree(t, imagetree.Tree{"nb-NO": icon, "no-NO": icon})
	rc := newRC(t)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	if _, err := imagesvalidate.Run(rc, imagesvalidate.Input{Dir: dir}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := stderr.String(); strings.Count(got, "warning: ") != 1 || !strings.Contains(got, `the listed code is "no-NO"`) {
		t.Errorf("stderr = %q, want one warning suggesting no-NO", got)
	}
}
