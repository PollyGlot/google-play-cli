package apply_test

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	applycmd "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/apply"
	pullcmd "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/pull"
)

const datedOffers = `{"subscriptionOffers":[
  {"packageName":"com.example.app","productId":"premium","basePlanId":"monthly","offerId":"intro","state":"ACTIVE","phases":[{"duration":"P1W"}],"startTime":"2026-11-20T00:00:00Z","endTime":"2026-12-31T23:59:59Z"}
]}`

func offerPatchMasks(t *testing.T, rt *subsRT) []string {
	t.Helper()
	var masks []string
	for i, call := range rt.calls {
		if !strings.HasPrefix(call, "PATCH ") {
			continue
		}
		u, err := url.Parse(rt.urls[i])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(u.Path, "/subscriptions/premium/basePlans/monthly/offers/intro") {
			t.Errorf("unexpected patch of %s", u.Path)
		}
		masks = append(masks, u.Query().Get("updateMask"))
	}
	return masks
}

func TestRun_offerDates(t *testing.T) {
	offer := func(dates string) string {
		return `{"offerId":"intro","state":"ACTIVE","phases":[{"duration":"P1W"}]` + dates + `}`
	}
	cases := []struct {
		name, dates, wantMask string
	}{
		{"unchanged", `,"startTime":"2026-11-20T00:00:00Z","endTime":"2026-12-31T23:59:59Z"`, ""},
		{"same instants written differently", `,"startTime":"2026-11-20T01:00:00+01:00","endTime":"2026-12-31T23:59:59.000Z"`, ""},
		{"end extended", `,"startTime":"2026-11-20T00:00:00Z","endTime":"2027-01-31T23:59:59Z"`, "endTime"},
		{"start moved", `,"startTime":"2026-11-21T00:00:00Z","endTime":"2026-12-31T23:59:59Z"`, "startTime"},
		{"end dropped", `,"startTime":"2026-11-20T00:00:00Z"`, "endTime"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &subsRT{offersBody: datedOffers}
			rc, stderr := newRC(t, rt)
			if _, err := applycmd.Run(rc, applycmd.Input{Package: "com.example.app", Dir: offersCatalog(t, offer(tc.dates))}); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got, want := strings.Contains(stderr.String(), "removes it"), tc.name == "end dropped"; got != want {
				t.Errorf("warned of a removed date = %v, want %v; stderr: %s", got, want, stderr)
			}
			masks := offerPatchMasks(t, rt)
			if tc.wantMask == "" {
				if m := rt.mutations(); len(m) != 0 {
					t.Fatalf("mutations = %v, want none", m)
				}
				return
			}
			if len(rt.mutations()) != 1 || len(masks) != 1 || masks[0] != tc.wantMask {
				t.Fatalf("mutations = %v with masks %q, want one patch masked %q", rt.mutations(), masks, tc.wantMask)
			}
		})
	}
}

func TestPullThenApply_datedOffer_isNoOp(t *testing.T) {
	rt := &subsRT{offersBody: datedOffers}
	rc, _ := newRC(t, rt)
	dir := t.TempDir()
	if _, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: dir}); err != nil {
		t.Fatalf("pull: %v", err)
	}
	pulled, err := os.ReadFile(filepath.Join(dir, "premium.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2026-11-20T00:00:00Z", "2026-12-31T23:59:59Z"} {
		if !strings.Contains(string(pulled), want) {
			t.Errorf("pulled file misses %s:\n%s", want, pulled)
		}
	}
	r, err := applycmd.Run(rc, applycmd.Input{Package: "com.example.app", Dir: dir})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if m := rt.mutations(); len(m) != 0 {
		t.Errorf("mutations = %v, want none", m)
	}
	var out bytes.Buffer
	if err := r.Renderers().Table(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no changes to apply") {
		t.Errorf("table %q should say no changes", out.String())
	}
}

func TestRun_droppedOfferDate_dryRunWarnsAndWritesNothing(t *testing.T) {
	rt := &subsRT{offersBody: datedOffers}
	rc, stderr := newRC(t, rt)
	dir := offersCatalog(t, `{"offerId":"intro","state":"ACTIVE","phases":[{"duration":"P1W"}],"startTime":"2026-11-20T00:00:00Z"}`)
	if _, err := applycmd.Run(rc, applycmd.Input{Package: "com.example.app", Dir: dir, DryRun: true}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if m := rt.mutations(); len(m) != 0 {
		t.Errorf("mutations = %v, want none", m)
	}
	if want := "offer premium/monthly/intro: the live endTime"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q misses %q", stderr, want)
	}
}
