package reconciletest_test

import (
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile"
	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile/reconciletest"
	"github.com/PollyGlot/google-play-cli/v2/internal/schemaindex"
)

func TestUncovered(t *testing.T) {
	schemas := map[string]schemaindex.Schema{
		"Product": {Properties: map[string]schemaindex.Property{
			"productId": {Type: "string"},
			"title":     {Type: "string"},
			"plans":     {Ref: "Plan", Repeated: true},
		}},
		"Plan": {Properties: map[string]schemaindex.Property{
			"state": {Type: "string"},
			"price": {Type: "string"},
		}},
	}
	title := reconcile.Field{Name: "title"}
	plans := reconcile.Field{Name: "plans", Normalize: reconcile.StripKeys("state")}
	covered := map[string]string{"Product.productId": "identity", "Plan.state": "output only"}

	cases := []struct {
		name     string
		managed  []reconcile.Field
		excluded map[string]string
		want     []string
	}{
		{"covered", []reconcile.Field{title, plans}, covered, nil},
		{"top-level field missed", []reconcile.Field{plans}, covered, []string{"ignores a change of Product.title"}},
		{"nested field stripped silently", []reconcile.Field{title, plans}, map[string]string{"Product.productId": "identity"}, []string{"ignores a change of Plan.state"}},
		{"excluded yet compared", []reconcile.Field{title, plans}, map[string]string{"Product.productId": "identity", "Plan.state": "output only", "Product.title": "x"}, []string{"Product.title is excluded but apply compares it"}},
		{"stale exclusion", []reconcile.Field{title, plans}, map[string]string{"Product.productId": "identity", "Plan.state": "output only", "Plan.gone": "x"}, []string{"Plan.gone is excluded but Discovery has no such field"}},
		{"exclusion without a reason", []reconcile.Field{title, plans}, map[string]string{"Product.productId": "identity", "Plan.state": ""}, []string{"Plan.state is excluded without a reason"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reconciletest.Uncovered(schemas, "Product", tc.managed, tc.excluded)
			if len(got) != len(tc.want) {
				t.Fatalf("problems = %q, want %q", got, tc.want)
			}
			for i, want := range tc.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %q does not say %q", got[i], want)
				}
			}
		})
	}
}
