package create

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifact"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/customapps"
	"github.com/PollyGlot/google-play-cli/v2/internal/team/addressing"
)

type Input struct {
	DeveloperID   string
	Title         string
	Language      string
	Organizations []string
	ArtifactPath  string
	Confirm       bool
	DryRun        bool
	SkipPreflight bool
}

type notEnrolledError struct {
	account string
	cause   error
}

func (e *notEnrolledError) Error() string {
	return fmt.Sprintf("developer account %s cannot create custom apps: enroll it in managed Google Play and grant the service account the account-level CAN_CREATE_MANAGED_PLAY_APPS capability (Play Console → Users & permissions), then retry: %v", e.account, e.cause)
}
func (e *notEnrolledError) Unwrap() error { return e.cause }

func classifyError(account string, err error) error {
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden {
		return &notEnrolledError{account: account, cause: err}
	}
	return err
}

func organizations(ids []string) []customapps.Organization {
	var out []customapps.Organization
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, customapps.Organization{OrganizationID: id})
		}
	}
	return out
}

type Payload struct {
	Account string
	Title   string
	Lang    string
	Orgs    []customapps.Organization
	DryRun  bool
	App     customapps.CustomApp
	Raw     json.RawMessage
}

func (p Payload) Renderers() output.Renderers {
	return output.Renderers{
		Table:    func(w io.Writer) error { return p.renderTable(w) },
		JSON:     func(w io.Writer) error { return p.renderJSON(w) },
		Markdown: func(w io.Writer) error { return p.renderMarkdown(w) },
	}
}

func (p Payload) renderTable(w io.Writer) error {
	if p.DryRun {
		_, err := fmt.Fprintf(w, "would create custom app %q (default language %s) on developer account %s (dry-run); requires --confirm\n", p.Title, p.Lang, p.Account)
		return err
	}
	if _, err := fmt.Fprintf(w, "packageName:   %s\n", p.App.PackageName); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "title:         %s\n", p.App.Title); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "languageCode:  %s\n", p.App.LanguageCode)
	return err
}

type dryRunView struct {
	DryRun        bool                      `json:"dryRun"`
	Account       string                    `json:"account"`
	Title         string                    `json:"title"`
	LanguageCode  string                    `json:"languageCode"`
	Organizations []customapps.Organization `json:"organizations,omitempty"`
	Requires      []string                  `json:"requires"`
}

func (p Payload) renderJSON(w io.Writer) error {
	if p.DryRun {
		return output.WriteJSON(w, dryRunView{
			DryRun:        true,
			Account:       p.Account,
			Title:         p.Title,
			LanguageCode:  p.Lang,
			Organizations: p.Orgs,
			Requires:      []string{"confirm"},
		})
	}
	_, err := w.Write(p.Raw)
	return err
}

func (p Payload) renderMarkdown(w io.Writer) error {
	if p.DryRun {
		_, err := fmt.Fprintf(w, "- **dry-run**: would create custom app `%s` (default language %s) on account `%s` (requires --confirm)\n", p.Title, p.Lang, p.Account)
		return err
	}
	if _, err := fmt.Fprintf(w, "- **packageName**: `%s`\n", p.App.PackageName); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "- **title**: %s\n", p.App.Title); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "- **languageCode**: %s\n", p.App.LanguageCode)
	return err
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	if strings.TrimSpace(in.ArtifactPath) == "" {
		return nil, &exit.UsageError{Msg: "missing artifact path: gplay customapps create --title … --default-language … <app.aab|app.apk> --confirm"}
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, &exit.UsageError{Msg: "missing --title: the custom app's display title is required"}
	}
	if strings.TrimSpace(in.Language) == "" {
		return nil, &exit.UsageError{Msg: "missing --default-language: the default listing language (BCP 47, e.g. en-US) is required"}
	}

	account, err := addressing.ForRun(rc, in.DeveloperID)
	if err != nil {
		return nil, err
	}

	if err := artifact.Verify(rc.Stderr, in.ArtifactPath, artifact.Expect{
		Kinds: []artifact.Kind{artifact.KindBundle, artifact.KindAPK},
	}, artifact.Options{Skip: in.SkipPreflight, Report: in.DryRun}); err != nil {
		return nil, err
	}

	orgs := organizations(in.Organizations)

	if in.DryRun {
		return Payload{Account: account, Title: in.Title, Lang: in.Language, Orgs: orgs, DryRun: true}, nil
	}

	if !in.Confirm {
		return nil, exit.SafetyFlag("confirm", "creating a custom app is irreversible (the API exposes no delete); pass --confirm to proceed (rehearse first with --dry-run)")
	}

	httpClient, err := rc.UploadClient()
	if err != nil {
		return nil, err
	}

	app, raw, err := customapps.Create(rc.Ctx, httpClient, account, in.ArtifactPath, customapps.CreateOpts{
		Title:         in.Title,
		LanguageCode:  in.Language,
		Organizations: orgs,
	})
	if err != nil {
		return nil, classifyError(account, err)
	}

	rc.Confirmf("created custom app %q on developer account %s: packageName %s", app.Title, account, app.PackageName)
	return Payload{Account: account, App: app, Raw: raw}, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
	)
	cmd := &cobra.Command{
		Use:   "create <app.aab|app.apk>",
		Short: "Create a managed Google Play private app (irreversible)",
		Long: `Create a private app distributed to one organisation through managed Google
Play, uploading the AAB/APK with the custom app's metadata in a single call.
This is the one Google Play Developer API path that creates an app record
(public apps can only be created in the Play Console).

The app is created on the Developer account (the account axis, not a package):
resolve the account through the gplay cascade (later wins): the active
Account's developer-id, .gplay/config.local.json, GPLAY_DEVELOPER_ID, then
--developer-id; an unresolved id fails with exit 10.

Pass --title, --default-language (BCP 47, e.g. en-US), and the artifact path.
Restrict the app to specific organizations with a repeatable --organization
<organizationId> (omit to default to the organization linked to the account).

Creating a custom app is IRREVERSIBLE: the API exposes no delete (and no
read), so the app permanently occupies the account. It therefore requires
--confirm (missing → exit 3); CI=true never auto-confirms. Rehearse first with
--dry-run (validates inputs and the artifact with zero HTTP). Before any byte
is uploaded the file is checked locally to really be an AAB or an APK; pass
--skip-preflight to upload it as-is. The account must be enrolled in managed
Google Play and the service account must hold the account-level
CAN_CREATE_MANAGED_PLAY_APPS capability; a 403 names both.

--output json passes the created CustomApp through verbatim (including the
output-only packageName). GPLAY_READONLY refuses the live write (exit 4).`,
		Example: `  # Rehearse: validate the inputs and the artifact, no HTTP call
  gplay customapps create app-release.aab --title "Example Field Kit" --default-language en-US --dry-run

  # Create it for one organization (irreversible: the API has no delete)
  gplay customapps create app-release.aab --title "Example Field Kit" --default-language en-US \
    --organization 0a1b2c3d4e --confirm`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			in.ArtifactPath = args[0]
			return kernel.RunCobra(cmd, boot, outputFlag, func(rc *kernel.RunContext) (output.Renderable, error) {
				return Run(rc, in)
			})
		},
	}
	output.RegisterFlag(cmd, &outputFlag)
	cmd.Flags().StringVar(&in.DeveloperID, "developer-id", "", "Play Console Developer account id (overrides the active Account's, env, and project-local)")
	cmd.Flags().StringVar(&in.Title, "title", "", "the custom app's display title (required)")
	cmd.Flags().StringVar(&in.Language, "default-language", "", "default listing language in BCP 47 (e.g. en-US) (required)")
	cmd.Flags().StringArrayVar(&in.Organizations, "organization", nil, "restrict to this organization id (repeatable; omit to default to the account's organization)")
	cmd.Flags().BoolVar(&in.Confirm, "confirm", false, "authorize the irreversible app creation")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "validate inputs and the artifact without any HTTP call (reports the --confirm requirement)")
	cmd.Flags().BoolVar(&in.SkipPreflight, "skip-preflight", false, "skip the local artifact check (that the file is an AAB or an APK) and upload it as-is")
	return cmd
}
