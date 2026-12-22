package vitals_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/vitals"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const releaseOptions = `{"tracks":[
 {"displayName":"Production","type":"PRODUCTION","servingReleases":[
  {"displayName":"1.4.0","versionCodes":["140","141"]}]},
 {"displayName":"Internal testing","type":"INTERNAL","servingReleases":[
  {"displayName":"1.5.0-rc1","versionCodes":["150"]},
  {"displayName":"1.4.0","versionCodes":["141"]}]},
 {"displayName":"Closed testing","type":"CLOSED"}]}`

func TestFetchReleaseFilterOptions_GETsTheAppsCustomMethod(t *testing.T) {
	rt := testkit.NewFake(testkit.Any(http.StatusOK, releaseOptions))
	raw, err := vitals.FetchReleaseFilterOptions(context.Background(), &http.Client{Transport: rt}, "com.example.app")
	if err != nil {
		t.Fatalf("FetchReleaseFilterOptions: %v", err)
	}
	c := lastCall(t, rt)
	if want := reportingRoot + ":fetchReleaseFilterOptions"; c.URL != want {
		t.Errorf("URL = %q, want %q", c.URL, want)
	}
	if c.Method != http.MethodGet {
		t.Errorf("verb = %q, want GET", c.Method)
	}
	if string(raw) != releaseOptions {
		t.Errorf("body not verbatim:\n got %s\nwant %s", raw, releaseOptions)
	}
}

func TestParseReleases_oneRowPerServingRelease(t *testing.T) {
	got, err := vitals.ParseReleases("com.example.app", []byte(releaseOptions))
	if err != nil {
		t.Fatalf("ParseReleases: %v", err)
	}
	want := []vitals.Release{
		{Track: "Production", TrackType: "PRODUCTION", Release: "1.4.0", VersionCodes: []string{"140", "141"}},
		{Track: "Internal testing", TrackType: "INTERNAL", Release: "1.5.0-rc1", VersionCodes: []string{"150"}},
		{Track: "Internal testing", TrackType: "INTERNAL", Release: "1.4.0", VersionCodes: []string{"141"}},
		{Track: "Closed testing", TrackType: "CLOSED"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows =\n %+v\nwant\n %+v", got, want)
	}
}
