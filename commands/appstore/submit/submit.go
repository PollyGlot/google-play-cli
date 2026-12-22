package submit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/commands/appstore/appstorecmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/appstore"
)

type Input struct {
	StorePackage string
	Package      string
	File         string
	Confirm      bool
	DryRun       bool
}

type summary struct {
	DeveloperName      string
	Locales            int
	ApkSets            int
	PolicyDeclarations int
}

func summarize(req appstore.UpdateHostedAppRequest) summary {
	s := summary{
		Locales:            len(req.ActiveLocalizedStoreListings),
		PolicyDeclarations: len(req.PolicyDeclarations),
	}
	if req.AppDetails != nil {
		s.DeveloperName = req.AppDetails.DeveloperName
	}
	if req.ActiveApks != nil {
		s.ApkSets = len(req.ActiveApks.ActiveApkSets)
	}
	return s
}

type Payload struct {
	StorePackage string
	Package      string
	Sum          summary
	DryRun       bool
	Raw          json.RawMessage
}

func (p Payload) Renderers() output.Renderers {
	return output.Renderers{
		Table:    func(w io.Writer) error { return p.renderTable(w) },
		JSON:     func(w io.Writer) error { return p.renderJSON(w) },
		Markdown: func(w io.Writer) error { return p.renderMarkdown(w) },
	}
}

func (p Payload) rows() [][2]string {
	return [][2]string{
		{"APP_STORE_PACKAGE_NAME", p.StorePackage},
		{"PACKAGE_NAME", p.Package},
		{"DEVELOPER_NAME", p.Sum.DeveloperName},
		{"LOCALES", fmt.Sprintf("%d", p.Sum.Locales)},
		{"APK_SETS", fmt.Sprintf("%d", p.Sum.ApkSets)},
		{"POLICY_DECLARATIONS", fmt.Sprintf("%d", p.Sum.PolicyDeclarations)},
	}
}

func (p Payload) renderTable(w io.Writer) error {
	if p.DryRun {
		_, err := fmt.Fprintf(w,
			"would submit hosted app %s in app store %s to Google review: %d locale(s), %d APK set(s), %d policy declaration(s) (dry-run); requires --confirm\n",
			p.Package, p.StorePackage, p.Sum.Locales, p.Sum.ApkSets, p.Sum.PolicyDeclarations)
		return err
	}
	for _, row := range p.rows() {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", row[0], row[1]); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "\nsubmitted to Google review: the submission is immediate and cannot be recalled\n")
	return err
}

func (p Payload) renderMarkdown(w io.Writer) error {
	if p.DryRun {
		_, err := fmt.Fprintf(w,
			"- **dry-run**: would submit hosted app `%s` in app store `%s` to Google review (%d locale(s), %d APK set(s), %d policy declaration(s)): requires --confirm\n",
			p.Package, p.StorePackage, p.Sum.Locales, p.Sum.ApkSets, p.Sum.PolicyDeclarations)
		return err
	}
	if _, err := fmt.Fprintf(w, "## appstore submit\n\n"); err != nil {
		return err
	}
	rows := make([][]string, 0, 6)
	for _, r := range p.rows() {
		rows = append(rows, []string{r[0], r[1]})
	}
	if err := output.MarkdownTable(w, []string{"FIELD", "VALUE"}, rows); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "\nSubmitted to Google review: the submission is immediate and cannot be recalled.\n")
	return err
}

type dryRunView struct {
	DryRun              bool     `json:"dryRun"`
	AppStorePackageName string   `json:"appStorePackageName"`
	PackageName         string   `json:"packageName"`
	DeveloperName       string   `json:"developerName,omitempty"`
	Locales             int      `json:"locales"`
	ApkSets             int      `json:"apkSets"`
	PolicyDeclarations  int      `json:"policyDeclarations"`
	Requires            []string `json:"requires"`
}

type submittedView struct {
	OK                  bool   `json:"ok"`
	AppStorePackageName string `json:"appStorePackageName"`
	PackageName         string `json:"packageName"`
	ReviewSubmitted     bool   `json:"reviewSubmitted"`
	DeveloperName       string `json:"developerName,omitempty"`
	Locales             int    `json:"locales"`
	ApkSets             int    `json:"apkSets"`
	PolicyDeclarations  int    `json:"policyDeclarations"`
}

func (p Payload) renderJSON(w io.Writer) error {
	if p.DryRun {
		return output.WriteJSON(w, dryRunView{
			DryRun:              true,
			AppStorePackageName: p.StorePackage,
			PackageName:         p.Package,
			DeveloperName:       p.Sum.DeveloperName,
			Locales:             p.Sum.Locales,
			ApkSets:             p.Sum.ApkSets,
			PolicyDeclarations:  p.Sum.PolicyDeclarations,
			Requires:            []string{"confirm"},
		})
	}
	return output.WriteAckOrRaw(w, p.Raw, submittedView{
		OK:                  true,
		AppStorePackageName: p.StorePackage,
		PackageName:         p.Package,
		ReviewSubmitted:     true,
		DeveloperName:       p.Sum.DeveloperName,
		Locales:             p.Sum.Locales,
		ApkSets:             p.Sum.ApkSets,
		PolicyDeclarations:  p.Sum.PolicyDeclarations,
	})
}

func readBody(rc *kernel.RunContext, file string) ([]byte, error) {
	file = strings.TrimSpace(file)
	if file == "" || file == "-" {
		if rc == nil || rc.Stdin == nil {
			return nil, exit.Usagef("no --file and no stdin to read the hosted app submission from: pass --file <path> or pipe the JSON body on stdin")
		}
		if file == "" && rc.StdinIsTerminal() {
			return nil, exit.Usagef("no --file, and stdin is a terminal: pass --file <path> or pipe the JSON body on stdin (--file - reads the terminal)")
		}
		b, err := io.ReadAll(rc.Stdin)
		if err != nil {
			return nil, exit.Usagef("cannot read the hosted app submission from stdin: %v", err)
		}
		return b, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, exit.Usagef("cannot read --file %s: %v", file, err)
	}
	return b, nil
}

func parseBody(body []byte) (appstore.UpdateHostedAppRequest, error) {
	var req appstore.UpdateHostedAppRequest
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return req, exit.Usagef("the hosted app submission body is empty: pass --file <path> or pipe the JSON body on stdin")
	}
	if json.Valid(body) && trimmed[0] != '{' {
		return req, exit.Usagef("the hosted app submission body must be a JSON object ({...}), not an array, string, number, boolean or null")
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return req, exit.Usagef("the hosted app submission body is not a valid UpdateAppStoreHostedAppRequest: %v", err)
	}
	return req, nil
}

func resolveTarget(rc *kernel.RunContext, flag string, bodyPkg string) (string, error) {
	bodyPkg = strings.TrimSpace(bodyPkg)
	pkg, err := rc.Package(flag)
	if err != nil {
		if bodyPkg == "" {
			return "", err
		}
		return bodyPkg, nil
	}
	if bodyPkg != "" && bodyPkg != pkg {
		return "", exit.Usagef(
			"the submission body names packageName %q but the resolved target is %q: pass --package %s, or remove packageName from the body (the --package flag and the .gplay/config.json pin win, and gplay will not pick between them silently)",
			bodyPkg, pkg, bodyPkg)
	}
	return pkg, nil
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	storePackage, err := appstorecmd.ResolveStorePackage(in.StorePackage)
	if err != nil {
		return nil, err
	}
	body, err := readBody(rc, in.File)
	if err != nil {
		return nil, err
	}
	req, err := parseBody(body)
	if err != nil {
		return nil, err
	}
	pkg, err := resolveTarget(rc, in.Package, req.PackageName)
	if err != nil {
		return nil, err
	}
	sum := summarize(req)

	if in.DryRun {
		return Payload{StorePackage: storePackage, Package: pkg, Sum: sum, DryRun: true}, nil
	}

	if !in.Confirm {
		return nil, exit.SafetyFlag("confirm",
			"submitting hosted app %s to Google review is immediate and irrevocable: there is no staging step and no way to recall the submission; pass --confirm to proceed (rehearse first with --dry-run)", pkg)
	}

	httpClient, err := rc.AuthedClient()
	if err != nil {
		return nil, err
	}

	raw, err := appstore.UpdateHostedApp(rc.Ctx, httpClient, storePackage, pkg, body)
	if err != nil {
		return nil, appstorecmd.ClassifyHostedApp(storePackage, pkg, err)
	}

	rc.Confirmf("submitted hosted app %s in app store %s to Google review (%d locale(s), %d APK set(s), %d policy declaration(s))",
		pkg, storePackage, sum.Locales, sum.ApkSets, sum.PolicyDeclarations)
	return Payload{StorePackage: storePackage, Package: pkg, Sum: sum, Raw: raw}, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
	)
	cmd := &cobra.Command{
		Use:   "submit",
		Short: "Submit a hosted app's assembled details to Google review (immediate, irrevocable)",
		Long: `Assemble a hosted app's details: developer identity, active APK sets,
per-locale Listings, policy questionnaire answers, and SUBMIT it to
Google for review, on behalf of a third-party Android app store.

The submission is IMMEDIATE and IRREVOCABLE: Google reviews what this call
sends, there is no staging step and no way to recall it. --confirm is therefore
mandatory (missing → exit 3); CI=true never auto-confirms. Rehearse first with
--dry-run, which reads and validates the file, resolves the target and reports
the counts with ZERO HTTP calls.

The whole request is a JSON file (--file <path>, or "-" / omitted to read
stdin) shaped like UpdateAppStoreHostedAppRequest. Without --file, a terminal
on stdin is refused (exit 2) instead of waited on. There is no flag set for it:
the policy declarations are a growing oneof and are not expressible as flags,
and one versionable file is what a CI job wants anyway. Every id in the body
comes from a prior upload: ` + "`gplay appstore apk upload`" + ` returns the apk ids,
` + "`gplay appstore image upload`" + ` the icon/screenshot ids, and
` + "`gplay appstore policy upload`" + ` the document ids cited by a policy
response. The declarationId and questionId values are Google's own: they come
from the review questionnaire, not from gplay.

  {
    "appDetails": {
      "developerName": "Example Inc.",
      "contactEmail": "dev@example.com",
      "developerWebsite": "https://example.com"
    },
    "activeApks": {
      "activeApkSets": [
        { "baseApkId": "apk-base-1", "splitApkId": ["apk-split-1"] }
      ]
    },
    "activeLocalizedStoreListings": [
      {
        "languageCode": "en-US",
        "appName": "Example",
        "shortDescription": "Short blurb",
        "fullDescription": "Full description",
        "appIconId": "img-icon-1",
        "screenshotId": ["img-shot-1", "img-shot-2"],
        "videoLink": "https://youtu.be/xxxxxxxxxxx"
      }
    ],
    "policyDeclarations": [
      {
        "declarationId": "decl-1",
        "responses": [
          { "questionId": "q1", "singleChoiceResponse": { "value": "yes" } },
          { "questionId": "q2", "documentResponse": { "documentId": "file-1", "nonExpiring": true } }
        ]
      }
    ]
  }

The file travels through VERBATIM: only packageName is overwritten with the
resolved target. gplay does not re-serialise your JSON from its own model, so a
field it has never seen (a question type Google added, a key it does not model)
still submits correctly, and a misspelled one is rejected BY GOOGLE rather than
silently dropped from a submission you cannot recall.

Addressing uses two identifiers, and mixing them up is the common mistake:

  --store-package  the app store's OWN package name (the caller: the
                   third-party store enrolled for alternative distribution),
                   falling back to $` + appstorecmd.EnvStorePackage + `
  --package        the hosted app's package name (the subject), defaulting to
                   the repo's .gplay/config.json pin when omitted

--package wins over a packageName in the file; a file naming a DIFFERENT app is
refused (exit 2) rather than resolved silently. A file with no packageName
inherits the resolved one.

` + "`gplay appstore create`" + ` must have run for this hosted app first. The call is
Edit-free: it opens no Edit and joins none. The response carries updateId, the
identifier of the version submitted in this update, which correlates later
publishing signals from Google with this update; --output json passes the API
response through verbatim, falling back to a gplay-shaped success object only
when the API answers with no body at all. GPLAY_READONLY refuses the write
(exit 4) but lets --dry-run run. A 403 names the app store enrollment the call
requires.`,
		Example: `  # Rehearse: validate the file and resolve the target, no HTTP call
  gplay appstore submit --file hosted-app.json --store-package com.example.store --dry-run

  # Submit to Google review (immediate and irrevocable)
  gplay appstore submit --file hosted-app.json --store-package com.example.store --confirm`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return kernel.RunCobra(cmd, boot, outputFlag, func(rc *kernel.RunContext) (output.Renderable, error) {
				return Run(rc, in)
			})
		},
	}
	output.RegisterFlag(cmd, &outputFlag)
	appstorecmd.RegisterStorePackageFlag(cmd, &in.StorePackage)
	cmd.Flags().StringVar(&in.Package, "package", "", "package name of the hosted app (overrides the .gplay/config.json pin; a body naming a DIFFERENT package is refused, not overridden)")
	cmd.Flags().StringVar(&in.File, "file", "", "path to the JSON UpdateAppStoreHostedAppRequest body (default: stdin, or '-')")
	cmd.Flags().BoolVar(&in.Confirm, "confirm", false, "authorize the immediate, irrevocable submission to Google review")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "validate the file and resolve the target without any HTTP call (reports the --confirm requirement)")
	return cmd
}
