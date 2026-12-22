package list

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
)

type Input struct {
	Package string
	Track   string
	Columns string
}

var columns = output.NewColumnSet(
	output.Column[tracks.ReleaseSummary]{Key: "name", Header: "NAME", Value: func(r tracks.ReleaseSummary) string { return r.ReleaseName }},
	output.Column[tracks.ReleaseSummary]{Key: "state", Header: "LIFECYCLE_STATE", Value: func(r tracks.ReleaseSummary) string { return r.ReleaseLifecycleState }},
	output.Column[tracks.ReleaseSummary]{Key: "track", Header: "TRACK", Value: func(r tracks.ReleaseSummary) string { return r.Track }},
	output.Column[tracks.ReleaseSummary]{Key: "versionCodes", Header: "VERSION_CODES", Value: func(r tracks.ReleaseSummary) string {
		codes := make([]string, len(r.ActiveArtifacts))
		for i, a := range r.ActiveArtifacts {
			codes[i] = strconv.FormatInt(a.VersionCode, 10)
		}
		return strings.Join(codes, ",")
	}},
)

type Payload struct {
	Raw      json.RawMessage
	Releases []tracks.ReleaseSummary
	Columns  []output.Column[tracks.ReleaseSummary]
}

func (p Payload) Renderers() output.Renderers {
	return output.Renderers{
		Table:    func(w io.Writer) error { return output.RenderTable(w, p.Columns, p.Releases) },
		JSON:     func(w io.Writer) error { return output.WriteJSON(w, p.Raw) },
		Markdown: func(w io.Writer) error { return output.RenderMarkdown(w, p.Columns, p.Releases) },
	}
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	if in.Track == "" {
		return nil, exit.Usagef("missing --track: pass --track <name> (internal, alpha, beta, production, or any closed-track name)")
	}
	pkg, err := rc.Package(in.Package)
	if err != nil {
		return nil, err
	}
	cols, err := columns.Resolve(in.Columns)
	if err != nil {
		return nil, err
	}
	hc, err := rc.AuthedClient()
	if err != nil {
		return nil, err
	}
	releases, raw, err := tracks.ListSummaries(rc.Ctx, hc, pkg, in.Track)
	if err != nil {
		return nil, err
	}
	return Payload{Raw: raw, Releases: releases, Columns: cols}, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var outputFlag string
	var in Input
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Show review and publication states of releases on a track",
		Long: `Read release lifecycle summaries directly from Google Play, without opening
an Edit. Distinguishes releases in review, approved but not published, rejected,
and published from drafts and releases not yet sent for review.

Unlike releases list, which shows rollout configuration (draft, inProgress,
halted, completed), this command reports releaseLifecycleState. A completed
rollout configuration alone does not establish publication. PUBLISHED includes
partial rollouts and halted releases that can be resumed; it does not mean 100%.

Read-only; returns up to 20 non-obsolete releases for --track. It does not report
review reasons or the state of unrelated Listing or policy changes.
--output json preserves the upstream response, including unknown fields.
Default columns: name, state, track, versionCodes.`,
		Example: `  gplay releases lifecycle list --package com.example.app --track production
  gplay releases lifecycle list --track internal --output json
  gplay releases lifecycle list --track production --columns name,state`,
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
	cmd.Flags().StringVar(&in.Track, "track", "", "track to inspect (internal, alpha, beta, production, or any closed-track name) (required)")
	cmd.Flags().StringVar(&in.Columns, "columns", "", "comma-separated table columns to show (default: "+strings.Join(columns.DefaultKeys(), ",")+")")
	return cmd
}
