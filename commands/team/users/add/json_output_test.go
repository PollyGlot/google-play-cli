package add_test

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/team/users/add"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

func TestRenderJSON_dryRun_golden(t *testing.T) {
	p := add.Payload{
		Email:       "dev@example.com",
		Permissions: []string{"CAN_VIEW_NON_FINANCIAL_DATA_GLOBAL", "CAN_REPLY_TO_REVIEWS_GLOBAL"},
		DryRun:      true,
	}
	outputtest.GoldenJSON(t, "dry_run.json.golden", p)
}

func TestRenderJSON_dryRunAdminWithWarning_golden(t *testing.T) {
	p := add.Payload{
		Email:       "admin@example.com",
		Permissions: []string{"CAN_MANAGE_PERMISSIONS_GLOBAL", "CAN_SEE_ALL_APPS"},
		Requires:    []string{"grant-admin"},
		Warnings:    []string{"permission CAN_SEE_ALL_APPS is deprecated; prefer CAN_VIEW_NON_FINANCIAL_DATA_GLOBAL"},
		DryRun:      true,
	}
	outputtest.GoldenJSON(t, "dry_run_admin_warning.json.golden", p)
}
