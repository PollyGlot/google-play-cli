package rollout

import (
	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
)

func RunHalt(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	return runState(rc, in, 0, "halted", orchestrator.Halt)
}

func NewHaltCommand(boot kernel.Boot) *cobra.Command {
	cmd := newStateCommand(boot, "halt",
		"Halt the staged rollout on the latest release of a track",
		`Set the latest release on --track to status=halted, preserving its
current userFraction so a later `+"`gplay releases resume`"+` picks up where it
left off.

Targets the latest release on the track; when two releases coexist pass
--version-code N or --release-name <name> to pick one.`,
		RunHalt)
	cmd.Example = `  # Freeze a production rollout that is going wrong (no --confirm: halting reaches no new user)
  gplay releases halt --track production

  # Pick one of two coexisting releases and preview the transition
  gplay releases halt --track production --version-code 1042 --dry-run`
	return cmd
}
