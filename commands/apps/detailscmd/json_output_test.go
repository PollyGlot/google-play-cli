package detailscmd_test

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/apps/detailscmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/details"
)

func TestRenderJSON_set_dryRun_golden(t *testing.T) {
	email := "dev@example.com"
	website := "https://example.com/support?lang=en&ref=<play>"
	p := detailscmd.SetPayload{
		Package: "com.example.app",
		Patch:   details.AppDetailsPatch{ContactEmail: &email, ContactWebsite: &website},
		DryRun:  true,
	}
	outputtest.GoldenJSON(t, "set_dry_run.json.golden", p)
}
