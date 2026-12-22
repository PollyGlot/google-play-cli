package tracks

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/PollyGlot/google-play-cli/v2/internal/apiregistry"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

var methodSummaries = apiregistry.MustResolve("androidpublisher.applications.tracks.releases.list")

type ArtifactSummary struct {
	VersionCode int64 `json:"versionCode"`
}

type ReleaseSummary struct {
	ReleaseName           string            `json:"releaseName"`
	ReleaseLifecycleState string            `json:"releaseLifecycleState"`
	Track                 string            `json:"track"`
	ActiveArtifacts       []ArtifactSummary `json:"activeArtifacts"`
}

func ListSummaries(ctx context.Context, hc *http.Client, pkg, track string) ([]ReleaseSummary, json.RawMessage, error) {
	var response struct {
		Releases []ReleaseSummary `json:"releases"`
	}
	raw, err := api.DoJSON(ctx, hc, api.Call{
		Method: methodSummaries, Target: pkg,
		Params: map[string]string{"applicationsId": pkg, "tracksId": track},
	}, &response)
	if err != nil {
		return nil, nil, err
	}
	return response.Releases, raw, nil
}
