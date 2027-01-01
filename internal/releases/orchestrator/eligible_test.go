package orchestrator_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
)

func trackOf(statuses ...string) string {
	releases := make([]string, len(statuses))
	for i, s := range statuses {
		code := string(rune('1' + i))
		fraction := ""
		if s == "inProgress" || s == "halted" {
			fraction = `,"userFraction":0.2`
		}
		releases[i] = `{"name":"r` + code + `","status":"` + s + `","versionCodes":["` + code + `"]` + fraction + `}`
	}
	return `{"track":"beta","releases":[` + strings.Join(releases, ",") + `]}`
}

func TestState_severalReleases_picksTheOnlyOneTheVerbActsOn(t *testing.T) {
	verbs := map[string]func(context.Context, *http.Client, orchestrator.StateOpts) (*orchestrator.Result, error){
		"halt": orchestrator.Halt, "resume": orchestrator.Resume, "rollout": orchestrator.Rollout, "complete": orchestrator.Complete,
	}
	cases := []struct {
		verb     string
		statuses []string
		want     int
		by       string
	}{
		{"halt", []string{"completed", "inProgress"}, 2, "inProgress"},
		{"halt", []string{"halted", "inProgress", "completed"}, 2, "inProgress"},
		{"halt", []string{"completed", "halted"}, 0, ""},
		{"halt", []string{"completed", "draft"}, 0, ""},
		{"halt", []string{"inProgress", "inProgress"}, 0, ""},
		{"halt", []string{"completed"}, 1, ""},
		{"resume", []string{"completed", "halted"}, 2, "halted"},
		{"resume", []string{"halted", "inProgress"}, 1, "halted"},
		{"resume", []string{"halted", "halted"}, 0, ""},
		{"resume", []string{"completed", "inProgress"}, 0, ""},
		{"rollout", []string{"completed", "inProgress"}, 2, "inProgress"},
		{"rollout", []string{"completed", "draft"}, 2, "draft"},
		{"rollout", []string{"draft", "inProgress", "completed"}, 2, "inProgress"},
		{"rollout", []string{"draft", "draft", "completed"}, 0, ""},
		{"rollout", []string{"inProgress", "inProgress", "draft"}, 0, ""},
		{"rollout", []string{"completed", "halted"}, 0, ""},
		{"complete", []string{"completed", "inProgress"}, 2, "inProgress"},
		{"complete", []string{"completed", "draft"}, 2, "draft"},
		{"complete", []string{"completed", "halted"}, 0, ""},
	}
	for _, tc := range cases {
		for _, plan := range []bool{false, true} {
			name := tc.verb + " " + strings.Join(tc.statuses, "+")
			if plan {
				name += " --plan"
			}
			t.Run(name, func(t *testing.T) {
				rt := newPromoteFake(stateAPI{
					editID: "edit-pick", sourceTrackGetResp: trackOf(tc.statuses...), trackUpdateRawResp: `{"track":"beta","releases":[]}`,
				})
				result, err := verbs[tc.verb](context.Background(), &http.Client{Transport: rt}, orchestrator.StateOpts{
					Package: "com.example.app", Track: "beta", UserFraction: 0.5, Plan: plan,
				})
				if tc.want == 0 {
					var ambiguous *orchestrator.AmbiguousReleaseError
					if !errors.As(err, &ambiguous) || ambiguous.ExitCode() != 60 || len(ambiguous.Candidates) != len(tc.statuses) {
						t.Fatalf("err = %v, want exit 60 listing the %d releases", err, len(tc.statuses))
					}
					return
				}
				if err != nil {
					t.Fatalf("err = %v, want release %d picked", err, tc.want)
				}
				if result.VersionCode != tc.want || result.PickedByStatus != tc.by {
					t.Errorf("picked %d by %q, want %d by %q", result.VersionCode, result.PickedByStatus, tc.want, tc.by)
				}
				if plan || tc.verb != "halt" {
					return
				}
				var sent struct {
					Releases []struct {
						Status       string   `json:"status"`
						VersionCodes []string `json:"versionCodes"`
					} `json:"releases"`
				}
				if err := json.Unmarshal(trackUpdateReq(rt), &sent); err != nil {
					t.Fatal(err)
				}
				if len(sent.Releases) != len(tc.statuses) {
					t.Fatalf("sent %d releases, want the %d on the track", len(sent.Releases), len(tc.statuses))
				}
				for i, r := range sent.Releases {
					want := tc.statuses[i]
					if i+1 == tc.want {
						want = "halted"
					}
					if r.VersionCodes[0] != strconv.Itoa(i+1) {
						t.Errorf("release %d sent as versionCode %s", i+1, r.VersionCodes[0])
					}
					if r.Status != want {
						t.Errorf("release %s sent as %s, want %s", r.VersionCodes[0], r.Status, want)
					}
				}
			})
		}
	}
}
