package create_test

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/tracks/create"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
)

func TestRenderJSON_dryRun_golden(t *testing.T) {
	p := create.Payload{
		Name:       "qa-team",
		Type:       tracks.TrackTypeClosedTesting,
		FormFactor: tracks.FormFactorDefault,
		Kind:       "custom",
		DryRun:     true,
	}
	outputtest.GoldenJSON(t, "dry_run.json.golden", p)
}
