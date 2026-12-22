package orchestrator_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

var (
	productionTracks = []string{"production", "wear:production", "automotive:production", "tv:production", "android_xr:production"}
	testingTracks    = []string{"beta", "wear:beta", "wear:qa", "automotive:internal", "production-candidates"}
)

func refusingFake(t *testing.T) *testkit.Fake {
	t.Helper()
	return newPromoteFake(promoteAPI{
		editID: "should-not-open",
		insertHandler: func(c testkit.Call) (int, string) {
			t.Errorf("edit opened despite missing --confirm: %s", c.Path)
			return http.StatusInternalServerError, ""
		},
	})
}

func assertConfirmRefusal(t *testing.T, rt *testkit.Fake, err error) {
	t.Helper()
	var safety *exit.SafetyFlagError
	if !errors.As(err, &safety) || safety.Flag != "confirm" || safety.ExitCode() != 3 {
		t.Fatalf("err = %v (%T), want *exit.SafetyFlagError naming confirm (exit 3)", err, err)
	}
	if touched(rt) {
		t.Errorf("calls = %v, want none before the --confirm guard", apiCalls(rt))
	}
}

func TestFormFactorProduction_rolloutAndCompleteNeedConfirm(t *testing.T) {
	for _, track := range productionTracks {
		t.Run("rollout "+track, func(t *testing.T) {
			rt := refusingFake(t)
			_, err := orchestrator.Rollout(context.Background(), &http.Client{Transport: rt}, orchestrator.StateOpts{
				Package: "com.example.app", Track: track, UserFraction: 0.5,
			})
			assertConfirmRefusal(t, rt, err)
		})
		t.Run("complete "+track, func(t *testing.T) {
			rt := refusingFake(t)
			_, err := orchestrator.Complete(context.Background(), &http.Client{Transport: rt}, orchestrator.StateOpts{
				Package: "com.example.app", Track: track,
			})
			assertConfirmRefusal(t, rt, err)
		})
		t.Run("rollout dry-run "+track, func(t *testing.T) {
			result, err := orchestrator.Rollout(context.Background(), nil, orchestrator.StateOpts{
				Package: "com.example.app", Track: track, UserFraction: 0.5, DryRun: true,
			})
			if err != nil {
				t.Fatalf("Rollout --dry-run: %v", err)
			}
			if !slices.Equal(result.Requires, []string{"confirm"}) {
				t.Errorf("Requires = %v, want [confirm]", result.Requires)
			}
		})
	}
}

func TestFormFactorTesting_rolloutAndCompleteProceedWithoutConfirm(t *testing.T) {
	for _, track := range testingTracks {
		t.Run(track, func(t *testing.T) {
			onTrack := `{"track":"` + track + `","releases":[{"name":"800","status":"inProgress","versionCodes":["800"],"userFraction":0.2}]}`
			rt := newPromoteFake(stateAPI{editID: "edit-ff", sourceTrackGetResp: onTrack})
			if _, err := orchestrator.Complete(context.Background(), &http.Client{Transport: rt}, orchestrator.StateOpts{
				Package: "com.example.app", Track: track,
			}); err != nil {
				t.Fatalf("Complete on %s without confirm: %v", track, err)
			}
		})
	}
}

func TestFormFactorProduction_promoteDefaultsToDraftAndCompleteNeedsConfirm(t *testing.T) {
	const source = `{"track":"wear:beta","releases":[{"name":"900","status":"completed","versionCodes":["900"]}]}`
	for _, track := range productionTracks {
		t.Run("default "+track, func(t *testing.T) {
			rt := newPromoteFake(promoteAPI{editID: "edit-ff-draft", sourceTrackGetResp: source})
			result, err := orchestrator.Promote(context.Background(), &http.Client{Transport: rt}, orchestrator.PromoteOpts{
				Package: "com.example.app", FromTrack: "wear:beta", ToTrack: track,
			})
			if err != nil {
				t.Fatalf("Promote: %v", err)
			}
			if body := string(trackUpdateReq(rt)); !strings.Contains(body, `"status":"draft"`) || result.Status != "draft" {
				t.Errorf("status = %q, body = %s, want a draft", result.Status, body)
			}
		})
		t.Run("complete "+track, func(t *testing.T) {
			rt := refusingFake(t)
			_, err := orchestrator.Promote(context.Background(), &http.Client{Transport: rt}, orchestrator.PromoteOpts{
				Package: "com.example.app", FromTrack: "wear:beta", ToTrack: track, State: orchestrator.Completed(),
			})
			assertConfirmRefusal(t, rt, err)
		})
	}
	for _, track := range testingTracks {
		t.Run("default "+track, func(t *testing.T) {
			rt := newPromoteFake(promoteAPI{editID: "edit-ff-beta", sourceTrackGetResp: source})
			result, err := orchestrator.Promote(context.Background(), &http.Client{Transport: rt}, orchestrator.PromoteOpts{
				Package: "com.example.app", FromTrack: "wear:alpha", ToTrack: track,
			})
			if err != nil {
				t.Fatalf("Promote: %v", err)
			}
			if result.Status != "completed" {
				t.Errorf("status = %q, want completed", result.Status)
			}
		})
	}
}

func TestFormFactorProduction_uploadDefaultsToDraftAndCompleteNeedsConfirm(t *testing.T) {
	for _, track := range productionTracks {
		t.Run("default "+track, func(t *testing.T) {
			result, err := orchestrator.Upload(context.Background(), nil, orchestrator.Opts{
				Package: "com.example.app", Track: track, Artifacts: []orchestrator.Artifact{{Path: writeFakeAAB(t)}}, DryRun: true,
			})
			if err != nil {
				t.Fatalf("Upload --dry-run: %v", err)
			}
			if result.Status != "draft" || len(result.Requires) != 0 {
				t.Errorf("status = %q, requires = %v, want a draft needing nothing", result.Status, result.Requires)
			}
		})
		t.Run("complete "+track, func(t *testing.T) {
			rt := refusingFake(t)
			_, err := orchestrator.Upload(context.Background(), &http.Client{Transport: rt}, orchestrator.Opts{
				Package: "com.example.app", Track: track, Artifacts: []orchestrator.Artifact{{Path: writeFakeAAB(t)}}, State: orchestrator.Completed(),
			})
			assertConfirmRefusal(t, rt, err)
		})
	}
	for _, track := range testingTracks {
		t.Run("default "+track, func(t *testing.T) {
			result, err := orchestrator.Upload(context.Background(), nil, orchestrator.Opts{
				Package: "com.example.app", Track: track, Artifacts: []orchestrator.Artifact{{Path: writeFakeAAB(t)}}, DryRun: true,
			})
			if err != nil {
				t.Fatalf("Upload --dry-run: %v", err)
			}
			if result.Status != "completed" {
				t.Errorf("status = %q, want completed", result.Status)
			}
		})
	}
}
