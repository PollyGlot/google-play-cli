package imagesvalidate_test

import (
	"testing"

	imagesvalidate "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/validate"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/imagevalidate"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

func TestRenderJSON_ok_golden(t *testing.T) {
	p := imagesvalidate.Payload{Dir: "./R&D/metadata", Slots: 4, Images: 9, RulesVersion: imagevalidate.RulesVersion, OK: true}
	outputtest.GoldenJSON(t, "ok.json.golden", p)
}
