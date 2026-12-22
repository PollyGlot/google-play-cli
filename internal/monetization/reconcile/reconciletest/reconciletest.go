package reconciletest

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/monetization/reconcile"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/schemaindex"
)

func AssertCovered(t *testing.T, resource string, managed []reconcile.Field, excluded map[string]string) {
	t.Helper()
	idx, err := schemaindex.Embedded()
	if err != nil {
		t.Fatalf("Embedded: %v", err)
	}
	for _, problem := range Uncovered(idx.Schemas, resource, managed, excluded) {
		t.Error(problem)
	}
}

func Uncovered(schemas map[string]schemaindex.Schema, resource string, managed []reconcile.Field, excluded map[string]string) []string {
	w := walker{schemas: schemas, managed: managed, excluded: excluded, seen: map[string]bool{}}
	w.walk(resource, func(v any) any { return v }, map[string]bool{})
	for field, reason := range excluded {
		if !w.seen[field] {
			w.report("%s is excluded but Discovery has no such field under %s: drop it", field, resource)
		}
		if reason == "" {
			w.report("%s is excluded without a reason", field)
		}
	}
	sort.Strings(w.problems)
	return w.problems
}

type walker struct {
	schemas  map[string]schemaindex.Schema
	managed  []reconcile.Field
	excluded map[string]string
	seen     map[string]bool
	problems []string
}

func (w *walker) report(format string, args ...any) {
	w.problems = append(w.problems, fmt.Sprintf(format, args...))
}

func (w *walker) walk(schema string, wrap func(any) any, open map[string]bool) {
	s, ok := w.schemas[schema]
	if !ok {
		w.report("Discovery has no schema %s", schema)
		return
	}
	if open[schema] {
		return
	}
	open[schema] = true
	defer delete(open, schema)
	for name, prop := range s.Properties {
		field := schema + "." + name
		w.seen[field] = true
		at := func(v any) any {
			if prop.Repeated {
				v = []any{v}
			}
			return wrap(map[string]any{name: v})
		}
		detected, err := w.detects(at("before"), at("after"))
		if err != nil {
			w.report("%s: %v", field, err)
			continue
		}
		if _, skip := w.excluded[field]; skip {
			if detected {
				w.report("%s is excluded but apply compares it: drop the exclusion or the managed field", field)
			}
			continue
		}
		if !detected {
			w.report("apply ignores a change of %s: manage the field or exclude it with a reason", field)
			continue
		}
		if prop.Ref != "" {
			w.walk(prop.Ref, at, open)
		}
	}
}

func (w *walker) detects(live, local any) (bool, error) {
	rawLive, err := json.Marshal(live)
	if err != nil {
		return false, err
	}
	rawLocal, err := json.Marshal(local)
	if err != nil {
		return false, err
	}
	plan, err := reconcile.Compute(
		map[string]json.RawMessage{"probe": rawLocal},
		map[string]json.RawMessage{"probe": rawLive},
		api.Source{}, w.managed)
	return len(plan.Patches) == 1, err
}
