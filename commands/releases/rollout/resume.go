package rollout

import (
	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
)

func RunResume(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	return runState(rc, in, 0, "resumed", orchestrator.Resume)
}

func NewResumeCommand(boot kernel.Boot) *cobra.Command {
	cmd := newStateCommand(boot, "resume",
		"Resume a halted rollout on the latest release of a track",
		`Set the latest release on --track back to status=inProgress, continuing
the rollout at the userFraction it was halted at.

Targets the latest release on the track; when two releases coexist pass
--version-code N or --release-name <name> to pick one.`,
		RunResume)
	cmd.Example = `  # Resume a halted production rollout at the fraction it stopped at
  gplay releases resume --track production --confirm

  # Preview first, without any HTTP call
  gplay releases resume --track production --dry-run --output json`
	return cmd
}
