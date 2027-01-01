package rollout

import (
	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
)

func RunComplete(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	return runState(rc, in, 0, "completed", orchestrator.Complete)
}

func NewCompleteCommand(boot kernel.Boot) *cobra.Command {
	cmd := newStateCommand(boot, "complete",
		"Complete the rollout of a track (ramp to 100%)",
		`Ramp a release on --track to status=completed, ending the staged
rollout: the release reaches every user, and carries no userFraction.

A track holds one completed release at most, so the release this replaces
(the previous full rollout) leaves the track in the same update, as in the
Play Console; its versionCodes are reported as superseded. Halted, other
inProgress and draft releases on the track are kept unchanged. --plan reads
the track and names that release before anything is sent.

Targets the only release on the track. When several coexist, it targets the
only inProgress one, or the only draft when none is inProgress. Anything else
is refused (exit 60): pass --version-code N or --release-name <name> to pick
one.`,
		RunComplete)
	cmd.Example = `  # See which release a full rollout would replace, without sending it
  gplay releases complete --track production --plan

  # Ramp the production rollout to 100% of users
  gplay releases complete --track production --confirm

  # Complete one of two coexisting releases on a Closed track
  gplay releases complete --track qa-team --release-name 2.4.0`
	return cmd
}
