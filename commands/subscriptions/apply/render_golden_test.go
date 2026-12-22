package apply_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/apply"
	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func renderPlan() reconcile.Plan {
	return reconcile.Plan{
		Creates:         []reconcile.Change{{ProductID: "premium"}},
		Patches:         []reconcile.Change{{ProductID: "basic", Fields: []string{"listings", "basePlans"}}},
		Deletes:         []reconcile.Change{{ProductID: "legacy"}},
		BasePlanDeletes: []reconcile.Change{{ProductID: "basic", ParentID: "old-monthly"}},
		OfferCreates:    []reconcile.Change{{ProductID: "premium", ParentID: "monthly", OfferID: "intro"}},
		OfferPatches:    []reconcile.Change{{ProductID: "basic", ParentID: "yearly", OfferID: "winback", Fields: []string{"phases"}}},
		OfferDeletes:    []reconcile.Change{{ProductID: "basic", ParentID: "yearly", OfferID: "stale"}},
		StateChanges: []reconcile.StateChange{
			{Kind: "basePlan", ProductID: "premium", BasePlanID: "monthly", From: "DRAFT", To: "ACTIVE"},
			{Kind: "offer", ProductID: "premium", BasePlanID: "monthly", OfferID: "intro", From: "DRAFT", To: "ACTIVE"},
			{Kind: "basePlan", ProductID: "basic", BasePlanID: "yearly", From: "ACTIVE", To: "INACTIVE"},
			{Kind: "offer", ProductID: "basic", BasePlanID: "yearly", OfferID: "winback", From: "ACTIVE", To: "INACTIVE"},
		},
		Unchanged: []string{"gold"},
	}
}

func TestRender_golden(t *testing.T) {
	cases := []struct {
		name string
		p    apply.Payload
	}{
		{"dryrun", apply.Payload{Package: "com.example.app", Plan: renderPlan(), DryRun: true, Requires: []string{"confirm"}}},
		{"applied", apply.Payload{Package: "com.example.app", Plan: renderPlan()}},
		{"nochange", apply.Payload{Package: "com.example.app", Plan: reconcile.Plan{Unchanged: []string{"gold"}}}},
	}
	for _, tc := range cases {
		r := tc.p.Renderers()
		for _, v := range []struct {
			ext    string
			render func(io.Writer) error
		}{{"table.txt", r.Table}, {"md", r.Markdown}, {"json", r.JSON}} {
			var buf bytes.Buffer
			if err := v.render(&buf); err != nil {
				t.Fatalf("%s.%s: %v", tc.name, v.ext, err)
			}
			testkit.Golden(t, "render/"+tc.name+"."+v.ext, buf.Bytes())
		}
	}
}
