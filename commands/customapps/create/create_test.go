package create_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"

	createcmd "github.com/PollyGlot/google-play-cli/v2/commands/customapps/create"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/config"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/team/addressing"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const createdApp = `{"title":"My Internal App","languageCode":"en-US","packageName":"com.example.internal"}`

const customSessionURI = "https://playcustomapp.googleapis.com/upload/session/xyz789"

type customRT struct {
	t *testing.T

	status int
	body   string

	mu        sync.Mutex
	calls     []string
	tokenHits int
	uploadURL string
	initBody  []byte
}

func (r *customRT) serve(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if resp, ok := testkit.TokenResponse(req); ok {
		r.tokenHits++
		r.calls = append(r.calls, "POST /token")
		return resp, nil
	}
	r.calls = append(r.calls, req.Method+" "+req.URL.Path)
	if req.Method == http.MethodPost && strings.Contains(req.URL.Host, "playcustomapp") {
		r.uploadURL = req.URL.String()
		r.initBody = testkit.ReadBody(req)
		status := r.status
		if status == 0 {
			status = 200
		}
		if status < 200 || status >= 300 {
			return testkit.Response(status, r.body), nil
		}
		resp := testkit.Response(status, "")
		resp.Header.Set("Location", customSessionURI)
		return resp, nil
	}
	if req.Method == http.MethodPut && req.URL.String() == customSessionURI {
		body := r.body
		if body == "" {
			body = createdApp
		}
		return testkit.Response(200, body), nil
	}
	r.t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
	return nil, nil
}

func signedSAJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, err := json.Marshal(map[string]any{
		"type":         "service_account",
		"project_id":   "test-proj",
		"private_key":  string(pemBytes),
		"client_email": "playci@test-proj.iam.gserviceaccount.com",
		"token_uri":    "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func newRC(t *testing.T, rt *customRT) (*kernel.RunContext, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(signedSAJSON(t))
	if err != nil {
		t.Fatalf("serviceaccount.Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: testkit.RoundTripFunc(rt.serve)})
	var stdout bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &stdout}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc, &stdout
}

func writeArtifact(t *testing.T, name string) string {
	t.Helper()
	return artifacttest.AAB(t, t.TempDir(), name, "com.example.app")
}

func exitOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) {
		t.Fatalf("err = %v (%T), want an ExitCode()", err, err)
	}
	return c.ExitCode()
}

func validInput(artifact string) createcmd.Input {
	return createcmd.Input{
		DeveloperID:  "1234567890",
		Title:        "My Internal App",
		Language:     "en-US",
		ArtifactPath: artifact,
		Confirm:      true,
	}
}

func TestRun_happyPath(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	r, err := createcmd.Run(rc, validInput(writeArtifact(t, "app.aab")))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rt.tokenHits == 0 {
		t.Errorf("no /token exchange; calls=%v", rt.calls)
	}
	for _, want := range []string{"/accounts/1234567890/customApps", "uploadType=resumable"} {
		if !strings.Contains(rt.uploadURL, want) {
			t.Errorf("upload url %q missing %q", rt.uploadURL, want)
		}
	}
	var jsonOut bytes.Buffer
	if err := r.Renderers().JSON(&jsonOut); err != nil {
		t.Fatalf("JSON render: %v", err)
	}
	if strings.TrimSpace(jsonOut.String()) != createdApp {
		t.Errorf("json = %s, want verbatim CustomApp pass-through", jsonOut.String())
	}
	if !strings.HasPrefix(stderr.String(), "✓ ") || !strings.Contains(stderr.String(), "com.example.internal") {
		t.Errorf("stderr missing ✓ line with the packageName:\n%s", stderr.String())
	}
}

func TestRun_missingConfirm_exit3_noNetwork(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)

	in := validInput(writeArtifact(t, "app.aab"))
	in.Confirm = false
	_, err := createcmd.Run(rc, in)
	if got := exitOf(t, err); got != 3 {
		t.Errorf("exit = %d, want 3; err=%v", got, err)
	}
	if !strings.Contains(err.Error(), "confirm") {
		t.Errorf("error should name --confirm: %v", err)
	}
	if len(rt.calls) != 0 {
		t.Errorf("missing --confirm must make no network call; calls=%v", rt.calls)
	}
}

func TestRun_403_refusal_namesCapability(t *testing.T) {
	rt := &customRT{t: t, status: 403, body: `{"error":{"code":403,"message":"permission denied","errors":[{"reason":"forbidden"}]}}`}
	rc, _ := newRC(t, rt)

	_, err := createcmd.Run(rc, validInput(writeArtifact(t, "app.aab")))
	if got := exitOf(t, err); got != 11 {
		t.Errorf("exit = %d, want 11; err=%v", got, err)
	}
	for _, want := range []string{"managed Google Play", "CAN_CREATE_MANAGED_PLAY_APPS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal should name %q: %v", want, err)
		}
	}
}

func TestRun_unresolvedDeveloperID_exit10_noNetwork(t *testing.T) {
	t.Setenv(addressing.EnvDeveloperID, "")
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)
	rc.Resolved = &config.Resolved{}

	in := validInput(writeArtifact(t, "app.aab"))
	in.DeveloperID = ""
	_, err := createcmd.Run(rc, in)
	if got := exitOf(t, err); got != 10 {
		t.Errorf("exit = %d, want 10; err=%v", got, err)
	}
	if len(rt.calls) != 0 {
		t.Errorf("unresolved developer-id must make no network call; calls=%v", rt.calls)
	}
}

func TestRun_dryRun_noNetwork_requiresArray(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	in := validInput(writeArtifact(t, "app.aab"))
	in.Confirm = false
	in.DryRun = true
	r, err := createcmd.Run(rc, in)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if len(rt.calls) != 0 {
		t.Errorf("dry-run must make no network call; calls=%v", rt.calls)
	}
	if strings.Contains(stderr.String(), "✓") {
		t.Errorf("dry-run must not write a ✓ line: %q", stderr.String())
	}
	if !strings.Contains(stderr.String(), "preflight") {
		t.Errorf("dry-run should report the artifact preflight: %q", stderr.String())
	}
	var jsonOut bytes.Buffer
	if err := r.Renderers().JSON(&jsonOut); err != nil {
		t.Fatalf("JSON render: %v", err)
	}
	var got struct {
		DryRun   bool     `json:"dryRun"`
		Account  string   `json:"account"`
		Requires []string `json:"requires"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &got); err != nil {
		t.Fatalf("decode dry-run json: %v\n%s", err, jsonOut.String())
	}
	if !got.DryRun {
		t.Errorf("dryRun = false, want true:\n%s", jsonOut.String())
	}
	if got.Account != "1234567890" {
		t.Errorf("account = %q, want 1234567890", got.Account)
	}
	if len(got.Requires) != 1 || got.Requires[0] != "confirm" {
		t.Errorf("requires = %v, want [confirm]", got.Requires)
	}
}

func TestRun_missingTitle_exit2_noNetwork(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)

	in := validInput(writeArtifact(t, "app.aab"))
	in.Title = ""
	_, err := createcmd.Run(rc, in)
	if got := exitOf(t, err); got != 2 {
		t.Errorf("exit = %d, want 2; err=%v", got, err)
	}
	if len(rt.calls) != 0 {
		t.Errorf("missing --title must make no network call; calls=%v", rt.calls)
	}
}

func TestRun_missingLanguage_exit2(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)

	in := validInput(writeArtifact(t, "app.aab"))
	in.Language = ""
	if got := exitOf(t, mustErr(createcmd.Run(rc, in))); got != 2 {
		t.Errorf("exit = %d, want 2", got)
	}
}

func TestRun_missingArtifact_exit20_noNetwork(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)

	in := validInput(filepath.Join(t.TempDir(), "nope.aab"))
	_, err := createcmd.Run(rc, in)
	if got := exitOf(t, err); got != 20 {
		t.Errorf("exit = %d, want 20; err=%v", got, err)
	}
	if len(rt.calls) != 0 {
		t.Errorf("missing artifact must make no network call; calls=%v", rt.calls)
	}
}

func TestRun_organizations_threadedToRequest(t *testing.T) {
	rt := &customRT{t: t}
	rc, _ := newRC(t, rt)

	in := validInput(writeArtifact(t, "app.aab"))
	in.Organizations = []string{"org-1", " ", "org-2"}
	if _, err := createcmd.Run(rc, in); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var meta struct {
		Organizations []map[string]string `json:"organizations"`
	}
	if err := json.Unmarshal(rt.initBody, &meta); err != nil {
		t.Fatalf("initiate body %q: %v", rt.initBody, err)
	}
	want := []map[string]string{{"organizationId": "org-1"}, {"organizationId": "org-2"}}
	if !reflect.DeepEqual(meta.Organizations, want) {
		t.Errorf("initiate body organizations = %v, want %v; body=%s", meta.Organizations, want, rt.initBody)
	}
}

func TestNewCommand_flags(t *testing.T) {
	cmd := createcmd.NewCommand(kernel.Boot{})
	for _, name := range []string{"developer-id", "title", "default-language", "organization", "confirm", "dry-run", "output"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing --%s flag", name)
		}
	}
}

func mustErr(_ output.Renderable, err error) error { return err }
