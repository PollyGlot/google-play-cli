package artifact_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifact"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

var afterDeadline = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

type fixture func(t *testing.T, dir, name string, m artifacttest.Manifest) string

var containers = []struct {
	name  string
	build fixture
	kind  artifact.Kind
}{
	{"aab", artifacttest.AABManifest, artifact.KindBundle},
	{"apk", artifacttest.APKManifest, artifact.KindAPK},
}

func TestInspect_readsTargetSDKAndFormFactorFromTheManifest(t *testing.T) {
	for _, c := range containers {
		for _, tc := range []struct {
			name     string
			features []artifacttest.Feature
			want     artifact.FormFactor
		}{
			{"no feature", nil, artifact.FormFactorPhone},
			{"watch", []artifacttest.Feature{{Name: "android.hardware.type.watch"}}, artifact.FormFactorWear},
			{"tv only", []artifacttest.Feature{{Name: "android.software.leanback"}}, artifact.FormFactorTV},
			{"tv optional", []artifacttest.Feature{{Name: "android.software.leanback", Optional: true}}, artifact.FormFactorPhone},
			{"automotive", []artifacttest.Feature{{Name: "android.hardware.camera"}, {Name: "android.hardware.type.automotive"}}, artifact.FormFactorAutomotive},
			{"xr", []artifacttest.Feature{{Name: "android.software.xr.api.spatial"}}, artifact.FormFactorXR},
		} {
			t.Run(c.name+"/"+tc.name, func(t *testing.T) {
				path := c.build(t, t.TempDir(), "app."+c.name, artifacttest.Manifest{Package: "com.example.app", TargetSDK: 35, Features: tc.features})
				got, err := artifact.Inspect(path)
				if err != nil {
					t.Fatalf("Inspect: %v", err)
				}
				if got.Kind != c.kind || got.Package != "com.example.app" || got.TargetSDK != 35 || got.FormFactor != tc.want {
					t.Fatalf("Inspect = %+v, want %s/com.example.app/35/%s", got, c.kind, tc.want)
				}
			})
		}
	}
}

func TestEvaluate_appliesTheRequirementInForceForTheFormFactor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		info   artifact.Info
		now    time.Time
		wantIn string
	}{
		{"phone below", artifact.Info{TargetSDK: 35, FormFactor: artifact.FormFactorPhone}, afterDeadline, "below API level 36"},
		{"phone at", artifact.Info{TargetSDK: 36, FormFactor: artifact.FormFactorPhone}, afterDeadline, ""},
		{"phone above", artifact.Info{TargetSDK: 37, FormFactor: artifact.FormFactorPhone}, afterDeadline, ""},
		{"wear below", artifact.Info{TargetSDK: 34, FormFactor: artifact.FormFactorWear}, afterDeadline, "below API level 35"},
		{"wear at", artifact.Info{TargetSDK: 35, FormFactor: artifact.FormFactorWear}, afterDeadline, ""},
		{"automotive at", artifact.Info{TargetSDK: 35, FormFactor: artifact.FormFactorAutomotive}, afterDeadline, ""},
		{"tv at", artifact.Info{TargetSDK: 34, FormFactor: artifact.FormFactorTV}, afterDeadline, ""},
		{"xr below", artifact.Info{TargetSDK: 33, FormFactor: artifact.FormFactorXR}, afterDeadline, "below API level 34"},
		{"on the effective date", artifact.Info{TargetSDK: 35, FormFactor: artifact.FormFactorPhone}, time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), "since 2026-08-31"},
		{"threshold not in force yet", artifact.Info{TargetSDK: 30, FormFactor: artifact.FormFactorPhone}, time.Date(2026, 8, 30, 23, 59, 0, 0, time.UTC), ""},
		{"undeclared target", artifact.Info{FormFactor: artifact.FormFactorPhone}, afterDeadline, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := artifact.Evaluate(tc.info, tc.now)
			if tc.wantIn == "" {
				if len(got) != 0 {
					t.Fatalf("Evaluate = %+v, want no finding", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != exit.CodeTargetSDKBelowRequirement || !strings.Contains(got[0].Message, tc.wantIn) {
				t.Fatalf("Evaluate = %+v, want one %s finding containing %q", got, exit.CodeTargetSDKBelowRequirement, tc.wantIn)
			}
		})
	}
}

func TestEvaluate_saysWhenThePhoneLevelWasAssumed(t *testing.T) {
	phone := artifact.Evaluate(artifact.Info{TargetSDK: 30, FormFactor: artifact.FormFactorPhone}, afterDeadline)
	wear := artifact.Evaluate(artifact.Info{TargetSDK: 30, FormFactor: artifact.FormFactorWear}, afterDeadline)
	if len(phone) != 1 || !strings.Contains(phone[0].Message, "phone and tablet level was assumed") {
		t.Errorf("phone finding = %+v, want it to say the default was assumed", phone)
	}
	if len(wear) != 1 || strings.Contains(wear[0].Message, "assumed") || !strings.Contains(wear[0].Message, "Wear OS") {
		t.Errorf("wear finding = %+v, want it to name Wear OS without an assumption", wear)
	}
}

func TestVerify_targetSDKPolicyWarnsRefusesOrStaysSilent(t *testing.T) {
	want := artifact.Expect{Package: "com.example.app"}
	for _, c := range containers {
		dir := t.TempDir()
		below := c.build(t, dir, "below."+c.name, artifacttest.Manifest{Package: "com.example.app", TargetSDK: 34})
		at := c.build(t, dir, "at."+c.name, artifacttest.Manifest{Package: "com.example.app", TargetSDK: 36})

		t.Run(c.name+"/below warns", func(t *testing.T) {
			var stderr bytes.Buffer
			if err := artifact.Verify(&stderr, below, want, artifact.Options{Policy: artifact.PolicyWarn, Now: afterDeadline}); err != nil {
				t.Fatalf("Verify: %v", err)
			}
			got := stderr.String()
			for _, w := range []string{"warning: [TARGET_SDK_BELOW_REQUIREMENT]", "targetSdkVersion 34", "API level 36", "2026-08-31", "--strict-preflight"} {
				if !strings.Contains(got, w) {
					t.Errorf("stderr = %q, want it to contain %q", got, w)
				}
			}
		})
		t.Run(c.name+"/below refused", func(t *testing.T) {
			var stderr bytes.Buffer
			err := artifact.Verify(&stderr, below, want, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline})
			var pe *artifact.PolicyError
			if !errors.As(err, &pe) {
				t.Fatalf("Verify error = %v, want *artifact.PolicyError", err)
			}
			if d := exit.Classify(err); d.ExitCode != 20 || d.Code != exit.CodeTargetSDKBelowRequirement {
				t.Errorf("Classify = %d/%s, want 20/%s", d.ExitCode, d.Code, exit.CodeTargetSDKBelowRequirement)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want the refusal to carry the finding alone", stderr.String())
			}
		})
		t.Run(c.name+"/at requirement silent", func(t *testing.T) {
			for _, p := range []artifact.Policy{artifact.PolicyWarn, artifact.PolicyRefuse} {
				var stderr bytes.Buffer
				if err := artifact.Verify(&stderr, at, want, artifact.Options{Policy: p, Now: afterDeadline}); err != nil {
					t.Fatalf("Verify(policy %d): %v", p, err)
				}
				if stderr.Len() != 0 {
					t.Errorf("stderr(policy %d) = %q, want silence", p, stderr.String())
				}
			}
		})
		t.Run(c.name+"/policy off ignores the target", func(t *testing.T) {
			var stderr bytes.Buffer
			if err := artifact.Verify(&stderr, below, want, artifact.Options{Now: afterDeadline}); err != nil || stderr.Len() != 0 {
				t.Fatalf("Verify = %v, stderr %q; want silence with the policy off", err, stderr.String())
			}
		})
	}
}

func TestVerify_unreadableTargetSDKIsANoteNeverARefusal(t *testing.T) {
	path := artifacttest.Zip(t, t.TempDir(), "app.apk", map[string][]byte{
		"AndroidManifest.xml": artifacttest.BinaryXMLManifest("com.example.app", false),
	})
	var stderr bytes.Buffer
	if err := artifact.Verify(&stderr, path, artifact.Expect{Package: "com.example.app"}, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline}); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !strings.Contains(stderr.String(), "target API level not checked") {
		t.Errorf("stderr = %q, want a note that the target API level was not checked", stderr.String())
	}
}
