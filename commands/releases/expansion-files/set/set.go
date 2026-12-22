package set

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/commands/edits/commitflags"
	"github.com/PollyGlot/google-play-cli/v2/commands/releases/expansion-files/expansionfilescmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/expansionfiles"
)

type Input struct {
	Package           string
	VersionCode       int
	Type              string
	ReferencesVersion int
	KeepEditOnFailure bool
	Commit            commitflags.Flags
	DryRun            bool
}

type Payload struct {
	VersionCode       int
	Type              string
	ReferencesVersion int
	DryRun            bool
	Raw               json.RawMessage
}

func (p Payload) Renderers() output.Renderers {
	return output.Renderers{
		Table: func(w io.Writer) error {
			verb := "set"
			if p.DryRun {
				verb = "would set"
			}
			_, err := fmt.Fprintf(w, "%s versionCode %d %s expansion file to reference versionCode %d%s\n", verb, p.VersionCode, p.Type, p.ReferencesVersion, dryRunSuffix(p.DryRun))
			return err
		},
		JSON: func(w io.Writer) error {
			if p.DryRun {
				return output.WriteJSON(w, map[string]any{"dryRun": true, "versionCode": p.VersionCode, "type": p.Type, "referencesVersion": p.ReferencesVersion})
			}
			_, err := w.Write(p.Raw)
			return err
		},
		Markdown: func(w io.Writer) error {
			_, err := fmt.Fprintf(w, "- **versionCode**: %d\n- **type**: %s\n- **referencesVersion**: %d\n", p.VersionCode, p.Type, p.ReferencesVersion)
			return err
		},
	}
}

func dryRunSuffix(dry bool) string {
	if dry {
		return " (dry-run)"
	}
	return ""
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	if in.VersionCode <= 0 {
		return nil, exit.Usagef("missing or invalid --version-code: the APK whose expansion config is being set is required")
	}
	if in.ReferencesVersion <= 0 {
		return nil, exit.Usagef("missing or invalid --references-version: the APK versionCode whose expansion file to reference is required")
	}
	ft, err := expansionfilescmd.NormalizeType(in.Type)
	if err != nil {
		return nil, err
	}
	pkg, err := rc.Package(in.Package)
	if err != nil {
		return nil, err
	}

	if in.DryRun {
		return Payload{VersionCode: in.VersionCode, Type: ft, ReferencesVersion: in.ReferencesVersion, DryRun: true}, nil
	}

	httpClient, err := rc.AuthedClient()
	if err != nil {
		return nil, err
	}
	explicitEditID, err := rc.ExplicitEditID(pkg)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err = edits.WithEdit(rc.Ctx, httpClient, pkg, edits.Options{KeepOnFailure: in.KeepEditOnFailure, ExplicitEditID: explicitEditID, Commit: in.Commit.For(rc, explicitEditID)}, func(editID string) error {
		r, e := expansionfiles.Update(rc.Ctx, httpClient, pkg, editID, in.VersionCode, ft, in.ReferencesVersion)
		raw = r
		return e
	})
	if err != nil {
		return nil, err
	}
	rc.ConfirmMutation(explicitEditID, "set versionCode %d %s expansion file to reference versionCode %d for %q", in.VersionCode, ft, in.ReferencesVersion, pkg)
	return Payload{VersionCode: in.VersionCode, Type: ft, ReferencesVersion: in.ReferencesVersion, Raw: raw}, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
	)
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Point an APK's expansion file at another APK's file",
		Long: `Declaratively set an APK's expansion file configuration to reference another
APK versionCode's already-uploaded expansion file (no new binary uploaded).
Wraps edits.expansionfiles.update (PUT) inside the Edit lifecycle.

LEGACY (OBB). --type is main or patch; --references-version is the APK
versionCode whose expansion file to point at. --dry-run validates inputs
without any HTTP call. GPLAY_READONLY refuses it.`,
		Example: `  # Point versionCode 1043 at the main expansion file already uploaded for 1042
  gplay releases expansion-files set --version-code 1043 --references-version 1042

  # Same for the patch file, validated without any HTTP call
  gplay releases expansion-files set --version-code 1043 --references-version 1042 --type patch --dry-run`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return kernel.RunCobra(cmd, boot, outputFlag, func(rc *kernel.RunContext) (output.Renderable, error) {
				return Run(rc, in)
			})
		},
	}
	output.RegisterFlag(cmd, &outputFlag)
	cmd.Flags().StringVar(&in.Package, "package", "", "Android package name (overrides .gplay/config.json pin)")
	cmd.Flags().IntVar(&in.VersionCode, "version-code", 0, "the APK versionCode whose expansion config is being set (required)")
	cmd.Flags().StringVar(&in.Type, "type", expansionfiles.TypeMain, "expansion file type: main or patch")
	cmd.Flags().IntVar(&in.ReferencesVersion, "references-version", 0, "the APK versionCode whose already-uploaded expansion file to reference (required)")
	cmd.Flags().BoolVar(&in.KeepEditOnFailure, "keep-edit-on-failure", false, "skip the auto-discard cleanup on failure (debug)")
	commitflags.Register(cmd, &in.Commit)
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "validate inputs without any HTTP call")
	return cmd
}
