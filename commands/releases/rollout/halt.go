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
		"Halt the staged rollout of a track",
		`Set a release on --track to status=halted, preserving its
current userFraction so a later `+"`gplay releases resume`"+` picks up where it
left off.

Targets the only release on the track. When several coexist, as in a staged
rollout next to the completed release it has not replaced yet, it targets the
only inProgress one. Anything else is refused (exit 60), and halting a
completed release next to a rollout in progress is never implied: pass
--version-code N or --release-name <name>.`,
		RunHalt)
	cmd.Example = `  # Freeze a production rollout that is going wrong (no --confirm: halting reaches no new user)
  gplay releases halt --track production

  # Pick one of two coexisting releases and preview the transition
  gplay releases halt --track production --version-code 1042 --dry-run`
	return cmd
}
