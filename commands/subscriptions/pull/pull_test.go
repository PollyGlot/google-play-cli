package pull_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"

	pullcmd "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/pull"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

type subsRT struct {
	mu         sync.Mutex
	calls      []string
	urls       []string
	status     int
	body       string
	offersBody string
}

func (r *subsRT) serve(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if resp, ok := testkit.TokenResponse(req); ok {
		r.calls = append(r.calls, "POST /token")
		return resp, nil
	}
	r.calls = append(r.calls, req.Method+" "+req.URL.Path)
	r.urls = append(r.urls, req.URL.String())
	if r.status != 0 {
		return testkit.Response(r.status, r.body), nil
	}
	if strings.Contains(req.URL.Path, "/subscriptions/-/basePlans/-/offers") {
		body := r.offersBody
		if body == "" {
			body = `{}`
		}
		return testkit.Response(http.StatusOK, body), nil
	}
	if strings.Contains(req.URL.RawQuery, "pageToken=p2") {
		return testkit.Response(http.StatusOK, `{"subscriptions":[{"productId":"pro","packageName":"com.example.app","listings":[{"languageCode":"en-US","title":"Pro & <Plus>"}]}]}`), nil
	}
	return testkit.Response(http.StatusOK, `{"subscriptions":[{"productId":"premium","packageName":"com.example.app","listings":[{"languageCode":"en-US","title":"Premium"}],"basePlans":[{"basePlanId":"monthly","state":"ACTIVE"}]}],"nextPageToken":"p2"}`), nil
}

func signedSAJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, _ := json.Marshal(map[string]any{"type": "service_account", "project_id": "p", "private_key": string(pemBytes), "client_email": "ci@p.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token"})
	return raw
}

func newRC(t *testing.T, rt *subsRT) *kernel.RunContext {
	t.Helper()
	sa, err := serviceaccount.Parse(signedSAJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: testkit.RoundTripFunc(rt.serve)})
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc
}

func TestRun_mirrorsLiveCatalogToDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stale.json"), []byte(`{"productId":"stale"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rt := &subsRT{}
	rc := newRC(t, rt)
	r, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: dir})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, u := range rt.urls {
		if strings.Contains(u, "/edits/") {
			t.Errorf("url %q must not open an Edit", u)
		}
	}
	var listPages, offerWalks int
	for _, u := range rt.urls {
		if strings.Contains(u, "/basePlans/-/offers") {
			offerWalks++
		} else {
			listPages++
		}
	}
	if listPages != 2 || offerWalks != 1 {
		t.Fatalf("want 2 list pages + 1 offers walk, got %d + %d (%v)", listPages, offerWalks, rt.urls)
	}
	b, err := os.ReadFile(filepath.Join(dir, "premium.json"))
	if err != nil {
		t.Fatalf("premium.json not written: %v", err)
	}
	if strings.Contains(string(b), "packageName") {
		t.Errorf("catalog file %s must strip packageName", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "pro.json")); err != nil {
		t.Errorf("pro.json not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "stale.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale.json should have been removed, stat err = %v", err)
	}
	var out bytes.Buffer
	if err := r.Renderers().JSON(&out); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	var envelope struct {
		Subscriptions []map[string]any `json:"subscriptions"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("json output %s: %v", out.String(), err)
	}
	if len(envelope.Subscriptions) != 2 {
		t.Errorf("merged envelope has %d subscriptions, want 2", len(envelope.Subscriptions))
	}
	pro, err := os.ReadFile(filepath.Join(dir, "pro.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"json output": out.Bytes(), "pro.json": pro} {
		if !strings.Contains(string(b), "Pro & <Plus>") {
			t.Errorf("%s must carry the title verbatim, got %s", name, b)
		}
	}
}

func TestRun_humanSummary(t *testing.T) {
	dir := t.TempDir()
	rt := &subsRT{}
	rc := newRC(t, rt)
	r, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: dir})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var out bytes.Buffer
	if err := r.Renderers().Table(&out); err != nil {
		t.Fatalf("Table: %v", err)
	}
	got := out.String()
	for _, want := range []string{"pulled 2 subscription(s)", "premium.json", "pro.json"} {
		if !strings.Contains(got, want) {
			t.Errorf("table %q missing %q", got, want)
		}
	}
}

func TestRun_embedsOffersUnderBasePlans(t *testing.T) {
	dir := t.TempDir()
	rt := &subsRT{offersBody: `{"subscriptionOffers":[{"packageName":"com.example.app","productId":"premium","basePlanId":"monthly","offerId":"intro","state":"ACTIVE","phases":[{"duration":"P1W"}]}]}`}
	rc := newRC(t, rt)
	r, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: dir})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	_ = r
	b, err := os.ReadFile(filepath.Join(dir, "premium.json"))
	if err != nil {
		t.Fatalf("premium.json: %v", err)
	}
	var sub struct {
		BasePlans []struct {
			BasePlanID string           `json:"basePlanId"`
			Offers     []map[string]any `json:"offers"`
		} `json:"basePlans"`
	}
	if err := json.Unmarshal(b, &sub); err != nil {
		t.Fatalf("decode premium.json: %v", err)
	}
	if len(sub.BasePlans) != 1 || len(sub.BasePlans[0].Offers) != 1 {
		t.Fatalf("premium.json basePlans = %+v, want monthly with 1 embedded offer", sub.BasePlans)
	}
	offer := sub.BasePlans[0].Offers[0]
	if offer["offerId"] != "intro" {
		t.Errorf("embedded offer = %v, want intro", offer)
	}
	if _, has := offer["packageName"]; has {
		t.Errorf("embedded offer %v must strip packageName", offer)
	}
	var js bytes.Buffer
	if err := r.Renderers().JSON(&js); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if strings.Contains(js.String(), `"offers"`) {
		t.Errorf("json %s must stay the plain subscriptions envelope (offers ride the files)", js.String())
	}
}

func TestRun_emptyLiveNonEmptyLocal_refuses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "premium.json"), []byte(`{"productId":"premium"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rt := &subsRT{status: 200, body: `{}`}
	rc := newRC(t, rt)
	_, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: dir})
	assertExit(t, err, 2)
	if !strings.Contains(err.Error(), "refusing to erase") {
		t.Errorf("refusal %q should explain the erase risk", err.Error())
	}
	if _, statErr := os.Stat(filepath.Join(dir, "premium.json")); statErr != nil {
		t.Errorf("premium.json must survive the refusal: %v", statErr)
	}
}

func TestRun_emptyLiveWithMalformedLocalFile_refusesAndKeepsEveryFile(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"premium.json": `{"productId":"premium"}`, "draft.json": `{not json`}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rt := &subsRT{status: 200, body: `{}`}
	_, err := pullcmd.Run(newRC(t, rt), pullcmd.Input{Package: "com.example.app", Dir: dir})
	assertExit(t, err, 2)
	if !strings.Contains(err.Error(), "refusing to erase") || !strings.Contains(err.Error(), "2 catalog file(s)") {
		t.Errorf("refusal %q should count both local files", err.Error())
	}
	for name := range files {
		if _, statErr := os.Stat(filepath.Join(dir, name)); statErr != nil {
			t.Errorf("%s must survive the refusal: %v", name, statErr)
		}
	}
}

func TestRun_missingPackage_exit2_noNetwork(t *testing.T) {
	rt := &subsRT{}
	rc := newRC(t, rt)
	_, err := pullcmd.Run(rc, pullcmd.Input{Dir: t.TempDir()})
	assertExit(t, err, 2)
	if len(rt.calls) != 0 {
		t.Errorf("must not reach the network; calls=%v", rt.calls)
	}
}

func TestRun_403_hintsAtMonetizationAccess(t *testing.T) {
	rt := &subsRT{status: 403, body: `{"error":{"message":"The caller does not have permission"}}`}
	rc := newRC(t, rt)
	_, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: t.TempDir()})
	assertExit(t, err, 11)
	if !strings.Contains(err.Error(), "monetization") {
		t.Errorf("403 refusal %q should hint at monetization access", err.Error())
	}
}

func TestRun_404_blamesThePackage(t *testing.T) {
	rt := &subsRT{status: 404, body: `{"error":{"code":404,"message":"Package not found"}}`}
	rc := newRC(t, rt)
	_, err := pullcmd.Run(rc, pullcmd.Input{Package: "com.example.app", Dir: t.TempDir()})
	assertExit(t, err, 30)
	if want := `package "com.example.app" not found`; !strings.Contains(err.Error(), want) {
		t.Errorf("error %q should say %s", err.Error(), want)
	}
}

func assertExit(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error with exit %d, got nil", want)
	}
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) {
		t.Fatalf("err %v has no ExitCode", err)
	}
	if got := c.ExitCode(); got != want {
		t.Errorf("exit = %d, want %d", got, want)
	}
}

func checkoutLinkedTo(t *testing.T, target string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, "monetization"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(repo, "monetization", "subscriptions")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
}

func victimDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"config.json", "acct.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"keep":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRun_defaultDirSymlinkedOutOfTheCheckout_refuses(t *testing.T) {
	victim := victimDir(t)
	checkoutLinkedTo(t, victim)
	rt := &subsRT{}

	_, err := pullcmd.Run(newRC(t, rt), pullcmd.Input{Package: "com.example.app"})
	assertExit(t, err, 2)
	if !strings.Contains(err.Error(), "--dir") {
		t.Errorf("refusal %q should name --dir as the deliberate way out", err.Error())
	}
	if len(rt.calls) != 0 {
		t.Errorf("must not reach the network; calls=%v", rt.calls)
	}
	entries, _ := os.ReadDir(victim)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, ","); got != "acct.json,config.json" {
		t.Errorf("victim directory holds %q, want it untouched (acct.json,config.json)", got)
	}
}

func TestRun_explicitDirThroughASymlink_isFollowed(t *testing.T) {
	target := t.TempDir()
	checkoutLinkedTo(t, target)

	if _, err := pullcmd.Run(newRC(t, &subsRT{}), pullcmd.Input{Package: "com.example.app", Dir: "monetization/subscriptions"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "premium.json")); err != nil {
		t.Errorf("premium.json was not written through the explicit --dir: %v", err)
	}
}

func TestRun_defaultDirInTheCheckout_isWritten(t *testing.T) {
	t.Chdir(t.TempDir())

	if _, err := pullcmd.Run(newRC(t, &subsRT{}), pullcmd.Input{Package: "com.example.app"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, name := range []string{"premium.json", "pro.json"} {
		if _, err := os.Stat(filepath.Join("monetization", "subscriptions", name)); err != nil {
			t.Errorf("%s missing from the default directory: %v", name, err)
		}
	}
}
