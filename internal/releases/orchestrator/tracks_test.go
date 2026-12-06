package orchestrator_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/exit"
	"github.com/PollyGlot/google-play-cli/internal/releases/orchestrator"
)

func TestIsProductionTrack(t *testing.T) {
	tests := map[string]bool{
		"production":            true,
		"wear:production":       true,
		"automotive:production": true,
		"tv:production":         true,
		"wear:production:beta":  false,
		"production:beta":       false,
		"beta":                  false,
		"wear:beta":             false,
		"wearproduction":        false,
		"":                      false,
	}
	for track, want := range tests {
		if got := orchestrator.IsProductionTrack(track); got != want {
			t.Errorf("IsProductionTrack(%q) = %v, want %v", track, got, want)
		}
	}
}

func TestFormFactorProductionTrack_confirmGate(t *testing.T) {
	for _, track := range []string{"wear:production", "automotive:production", "tv:production"} {
		t.Run(track+" complete without confirm refuses", func(t *testing.T) {
			rt := newPromoteFake(stateAPI{editID: "should-not-open"})
			hc := &http.Client{Transport: rt}

			_, err := orchestrator.Complete(context.Background(), hc, orchestrator.StateOpts{
				Package: "com.example.app",
				Track:   track,
			})
			var confirmErr *exit.SafetyFlagError
			if !errors.As(err, &confirmErr) {
				t.Fatalf("err = %v (%T), want *exit.SafetyFlagError", err, err)
			}
			if confirmErr.ExitCode() != 3 {
				t.Errorf("ExitCode() = %d, want 3", confirmErr.ExitCode())
			}
			if confirmErr.Flag != "confirm" {
				t.Errorf("Flag = %q, want confirm", confirmErr.Flag)
			}
			if touched(rt) {
				t.Errorf("expected zero HTTP calls before confirm guard, saw: %v", apiCalls(rt))
			}
		})

		t.Run(track+" rollout dry-run lists confirm", func(t *testing.T) {
			rt := newPromoteFake(stateAPI{editID: "should-not-open"})
			hc := &http.Client{Transport: rt}

			result, err := orchestrator.Rollout(context.Background(), hc, orchestrator.StateOpts{
				Package:      "com.example.app",
				Track:        track,
				UserFraction: 0.05,
				DryRun:       true,
			})
			if err != nil {
				t.Fatalf("Rollout dry-run: %v", err)
			}
			if strings.Join(result.Requires, ",") != "confirm" {
				t.Errorf("Requires = %v, want [confirm]", result.Requires)
			}
			if touched(rt) {
				t.Errorf("dry-run reached the API: %v", apiCalls(rt))
			}
		})
	}
}

func TestPromote_toFormFactorProduction_safeDefault_sendsDraftStatus(t *testing.T) {
	for _, track := range []string{"wear:production", "automotive:production", "tv:production"} {
		t.Run(track, func(t *testing.T) {
			rt := newPromoteFake(promoteAPI{
				editID:             "edit-promote-prod",
				sourceTrackGetResp: `{"track":"internal","releases":[{"name":"200","status":"completed","versionCodes":["200"],"userFraction":1.0}]}`,
				trackUpdateRawResp: `{"track":"` + track + `","releases":[{"name":"200","status":"draft","versionCodes":["200"]}]}`,
			})
			hc := &http.Client{Transport: rt}

			result, err := orchestrator.Promote(context.Background(), hc, orchestrator.PromoteOpts{
				Package:   "com.example.app",
				FromTrack: "internal",
				ToTrack:   track,
			})
			if err != nil {
				t.Fatalf("Promote: %v", err)
			}

			body := string(trackUpdateReq(rt))
			if !strings.Contains(body, `"status":"draft"`) {
				t.Errorf("%s safe-default: body = %s, want status=draft", track, body)
			}
			if strings.Contains(body, `"userFraction"`) {
				t.Errorf("%s safe-default: body = %s, want userFraction omitted for draft", track, body)
			}
			if result.Status != "draft" {
				t.Errorf("result.Status = %q, want draft", result.Status)
			}
		})
	}
}

func TestRollout_toFormFactorProduction_withConfirmWrites(t *testing.T) {
	rt := newPromoteFake(stateAPI{
		editID:             "edit-rollout-wear",
		sourceTrackGetResp: `{"track":"wear:production","releases":[{"name":"142","status":"draft","versionCodes":["142"]}]}`,
		trackUpdateRawResp: `{"track":"wear:production","releases":[{"name":"142","status":"inProgress","versionCodes":["142"],"userFraction":0.05}]}`,
	})
	hc := &http.Client{Transport: rt}

	result, err := orchestrator.Rollout(context.Background(), hc, orchestrator.StateOpts{
		Package:      "com.example.app",
		Track:        "wear:production",
		UserFraction: 0.05,
		Confirm:      true,
	})
	if err != nil {
		t.Fatalf("Rollout: %v", err)
	}
	if result.Status != "inProgress" {
		t.Errorf("Status = %q, want inProgress", result.Status)
	}
	assertSequence(t, apiCalls(rt), wantStateSequence("com.example.app", "edit-rollout-wear", "wear:production"))
}
