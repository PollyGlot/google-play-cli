package next

import (
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/artifacts"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
)

const (
	KindTrack  = "track"
	KindBundle = "bundle"
	KindApk    = "apk"
)

type Input struct {
	Package string
}

type Source struct {
	Kind    string `json:"kind"`
	Track   string `json:"track,omitempty"`
	Release string `json:"release,omitempty"`
}

type Result struct {
	Package            string  `json:"package"`
	NextVersionCode    int64   `json:"nextVersionCode"`
	HighestVersionCode int64   `json:"highestVersionCode,omitempty"`
	FoundIn            *Source `json:"foundIn,omitempty"`
}

func (r Result) Renderers() output.Renderers {
	return output.Renderers{
		Table:    func(w io.Writer) error { _, err := fmt.Fprintln(w, r.NextVersionCode); return err },
		JSON:     func(w io.Writer) error { return output.WriteJSON(w, r) },
		Markdown: func(w io.Writer) error { return renderMarkdown(w, r) },
	}
}

func renderMarkdown(w io.Writer, r Result) error {
	if _, err := fmt.Fprintf(w, "- **Next versionCode**: %d\n", r.NextVersionCode); err != nil {
		return err
	}
	if r.FoundIn == nil {
		_, err := fmt.Fprintln(w, "- **Highest versionCode**: none (no artifact uploaded, no release on any track)")
		return err
	}
	_, err := fmt.Fprintf(w, "- **Highest versionCode**: %d\n- **Found in**: %s\n", r.HighestVersionCode, describe(*r.FoundIn))
	return err
}

func describe(s Source) string {
	if s.Kind != KindTrack {
		return s.Kind
	}
	if s.Release == "" {
		return "track " + s.Track
	}
	return fmt.Sprintf("track %s, release %s", s.Track, s.Release)
}

func Compute(pkg string, trks []tracks.Track, bundles artifacts.BundlesListResponse, apks artifacts.ApksListResponse) (Result, error) {
	res := Result{Package: pkg}
	consider := func(code int64, src Source) {
		if code > res.HighestVersionCode {
			res.HighestVersionCode = code
			res.FoundIn = &src
		}
	}
	for _, t := range trks {
		for _, rel := range t.Releases {
			for _, vc := range rel.VersionCodes {
				code, err := strconv.ParseInt(vc, 10, 64)
				if err != nil {
					return Result{}, api.DecodeFailure(api.Error{
						Operation: "tracks.list", Package: pkg,
						Message: fmt.Sprintf("decode response: track %q holds versionCode %q, not an integer", t.Track, vc), Cause: err,
					})
				}
				consider(code, Source{Kind: KindTrack, Track: t.Track, Release: rel.Name})
			}
		}
	}
	for _, b := range bundles.Bundles {
		consider(b.VersionCode, Source{Kind: KindBundle})
	}
	for _, a := range apks.Apks {
		consider(a.VersionCode, Source{Kind: KindApk})
	}
	res.NextVersionCode = res.HighestVersionCode + 1
	return res, nil
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	pkg, err := rc.Package(in.Package)
	if err != nil {
		return nil, err
	}
	httpClient, err := rc.AuthedClient()
	if err != nil {
		return nil, err
	}

	var (
		trks    []tracks.Track
		bundles artifacts.BundlesListResponse
		apks    artifacts.ApksListResponse
	)
	read := func(editID string) error {
		var e error
		if trks, _, e = tracks.List(rc.Ctx, httpClient, pkg, editID); e != nil {
			return e
		}
		if bundles, _, e = artifacts.ListBundles(rc.Ctx, httpClient, pkg, editID); e != nil {
			return e
		}
		apks, _, e = artifacts.ListApks(rc.Ctx, httpClient, pkg, editID)
		return e
	}

	explicitEditID, err := rc.ExplicitEditID(pkg)
	if err != nil {
		return nil, err
	}
	if explicitEditID != "" {
		err = read(explicitEditID)
	} else {
		err = edits.WithReadOnlyEdit(rc.Ctx, httpClient, pkg, read)
	}
	if err != nil {
		return nil, err
	}
	res, err := Compute(pkg, trks, bundles, apks)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
	)
	cmd := &cobra.Command{
		Use:   "next",
		Short: "Print the next free versionCode for an app",
		Long: `Print the next versionCode an upload can use: the highest versionCode held
by any uploaded App Bundle or APK, or by any release on any track (halted and
draft releases and closed tracks included), plus one. An app with no upload
and no release prints 1.

Without --output it prints the bare integer and a newline, whatever the TTY,
CI or $GPLAY_DEFAULT_OUTPUT, so it can feed a build step:

  VERSION_CODE=$(gplay releases version-code next)

On failure stdout stays empty and the exit code is the failure's, so the
assignment above fails loudly instead of capturing an error message.

Reads edits.tracks.list, edits.bundles.list and edits.apks.list inside a
read-only Edit (open, read, discard; nothing is committed). When an explicit
Edit is pinned for the package (` + "`gplay edits begin`" + `), the reads happen inside it
instead, so a versionCode already uploaded there and not yet committed counts.

--output json is a gplay document, not an API response:
{"package","nextVersionCode","highestVersionCode","foundIn":{"kind","track","release"}},
where kind is track, bundle or apk (track and release are set for a track
release only). When several places hold the highest versionCode, a track
release is named before a bundle, and a bundle before an APK.
highestVersionCode and foundIn are omitted when nothing was found.`,
		Example: `  gplay releases version-code next
  VERSION_CODE=$(gplay releases version-code next --package com.example.app)
  gplay releases version-code next --output json`,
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
	return cmd
}
