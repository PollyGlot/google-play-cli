package orchestrator

import (
	"context"
	"net/http"
	"slices"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
)

type UploadPlan struct {
	Track   string         `json:"track"`
	Release tracks.Release `json:"release"`
	Displaced
}

func planUpload(ctx context.Context, hc *http.Client, opts Opts) (*Result, error) {
	declared, err := declaredVersionCodes(opts.Artifacts)
	if err != nil {
		return nil, err
	}
	release := buildRelease(declared, opts)
	if slices.Contains(declared, 0) {
		release.Name = opts.ReleaseName
		release.VersionCodes = slices.DeleteFunc(release.VersionCodes, func(c string) bool { return c == "0" })
	}

	var onTrack []tracks.Release
	read := func(editID string) error {
		var err error
		if release.ReleaseNotes, _, err = uploadNotes(ctx, hc, opts, editID); err != nil {
			return err
		}
		t, _, err := tracks.Get(ctx, hc, opts.Package, editID, opts.Track)
		if err != nil {
			return &DestinationReadError{Err: err}
		}
		onTrack = t.Releases
		return nil
	}
	if opts.ExplicitEditID != "" {
		err = read(opts.ExplicitEditID)
	} else {
		err = edits.WithReadOnlyEdit(ctx, hc, opts.Package, read)
	}
	if err != nil {
		return nil, err
	}
	return &Result{
		Track:        opts.Track,
		VersionCode:  plannedVersionCode(declared),
		ReleaseName:  release.Name,
		Status:       release.Status,
		UserFraction: release.UserFraction,
		Upload:       &UploadPlan{Track: opts.Track, Release: release, Displaced: displacedBy(release.Status, onTrack)},
	}, nil
}
