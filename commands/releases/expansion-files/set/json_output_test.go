package set_test

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/expansion-files/set"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

func TestRenderJSON_dryRun_golden(t *testing.T) {
	p := set.Payload{VersionCode: 142, Type: "main", ReferencesVersion: 141, DryRun: true}
	outputtest.GoldenJSON(t, "dry_run.json.golden", p)
}
