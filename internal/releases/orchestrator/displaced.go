package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
)

type Displaced struct {
	Superseded   []tracks.Release `json:"superseded"`
	KeepsServing []tracks.Release `json:"keepsServing"`
}

func displacedBy(status string, onTrack []tracks.Release) Displaced {
	d := Displaced{Superseded: []tracks.Release{}, KeepsServing: []tracks.Release{}}
	for _, r := range onTrack {
		if r.Status == tracks.StatusCompleted && status != tracks.StatusCompleted {
			d.KeepsServing = append(d.KeepsServing, r)
		} else {
			d.Superseded = append(d.Superseded, r)
		}
	}
	return d
}

func (r *Result) DisplacedNote() string {
	note := ""
	if codes := joinVersionCodes(r.Displaced.Superseded, r.RetainedVersionCodes...); codes != "" {
		note += ", superseded versionCode " + codes
	}
	for _, s := range r.Displaced.Superseded {
		if len(s.VersionCodes) == 0 {
			note += fmt.Sprintf(", superseded %s release %q (no versionCode)", s.Status, s.Name)
		}
	}
	if codes := joinVersionCodes(r.Displaced.KeepsServing); codes != "" {
		note += ", versionCode " + codes + " keeps serving "
		if r.Status == tracks.StatusInProgress {
			note += "the users this rollout does not reach"
		} else {
			note += "every user"
		}
	}
	return note
}

func DescribeRelease(r tracks.Release) string {
	name := r.Name
	if name == "" {
		name = "(unnamed)"
	}
	return fmt.Sprintf("%s [versionCodes %s], %s", name, strings.Join(r.VersionCodes, ", "), r.Status)
}

func DescribeReleases(rs []tracks.Release) string {
	if len(rs) == 0 {
		return "none"
	}
	s := make([]string, len(rs))
	for i, r := range rs {
		s[i] = DescribeRelease(r)
	}
	return strings.Join(s, "; ")
}

func joinVersionCodes(releases []tracks.Release, except ...int) string {
	var codes []string
	for _, r := range releases {
		for _, c := range versionCodes(r) {
			if !slices.Contains(except, c) {
				codes = append(codes, strconv.Itoa(c))
			}
		}
	}
	return strings.Join(codes, ", ")
}

func releasesOnTrack(ctx context.Context, hc *http.Client, pkg, editID, track string) ([]tracks.Release, error) {
	t, _, err := tracks.Get(ctx, hc, pkg, editID, track)
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return t.Releases, nil
}
