package imagevalidate

import (
	"errors"
	"image"
	"io"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
)

func TestCheckContent_refusesARegisteredFormatOtherThanPNGOrJPEG(t *testing.T) {
	image.RegisterFormat("fake", "FAKE",
		func(io.Reader) (image.Image, error) { return nil, errors.New("not decoded") },
		func(io.Reader) (image.Config, error) { return image.Config{Width: 512, Height: 512}, nil })

	got := checkContent("en-US", images.Icon, 0, 4, strings.NewReader("FAKE"), rule{})
	if len(got) != 1 || got[0].Rule != "format" || !strings.Contains(got[0].Message, `"fake"`) {
		t.Fatalf("problems = %+v, want one format problem naming \"fake\"", got)
	}
}
