package create_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	createcmd "github.com/PollyGlot/google-play-cli/v2/commands/device-tiers/create"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const createdBody = `{"deviceTierConfigId":"42","deviceGroups":[{"name":"high"}],"deviceTierSet":{"deviceTiers":[{"level":0}]}}`

func newFake() *testkit.Fake {
	return testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		return http.StatusOK, createdBody, c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/deviceTierConfigs")
	})
}

func signedSAJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, _ := json.Marshal(map[string]any{
		"type": "service_account", "project_id": "p", "private_key": string(pemBytes),
		"client_email": "ci@p.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token",
	})
	return raw
}

func newRC(t *testing.T, rt http.RoundTripper) *kernel.RunContext {
	t.Helper()
	sa, err := serviceaccount.Parse(signedSAJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc
}

func writeJSON(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return p
}

func exitOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) {
		t.Fatalf("err = %v (%T), want ExitCode()", err, err)
	}
	return c.ExitCode()
}

func TestRun_happyPath_postsAndPassesThrough(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	r, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: writeJSON(t, `{"deviceGroups":[{"name":"high"}]}`)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	calls := fake.Calls()
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want the one create POST", calls)
	}
	if strings.Contains(calls[0].URL, "/edits/") {
		t.Errorf("create must not use an Edit; url=%s", calls[0].URL)
	}
	var out bytes.Buffer
	if err := r.Renderers().JSON(&out); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if strings.TrimSpace(out.String()) != createdBody {
		t.Errorf("json = %s, want verbatim pass-through", out.String())
	}
	if !strings.HasPrefix(stderr.String(), "✓ ") || !strings.Contains(stderr.String(), "42") {
		t.Errorf("stderr missing ✓ with new id:\n%s", stderr.String())
	}
}

func TestRun_rejectsDeviceTierConfigId_exit20(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	_, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: writeJSON(t, `{"deviceTierConfigId":"7","deviceGroups":[]}`)})
	if got := exitOf(t, err); got != 20 {
		t.Errorf("exit = %d, want 20; err=%v", got, err)
	}
	if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
		t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
	}
}

func TestRun_malformedJSON_exit20(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	_, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: writeJSON(t, `not json`)})
	if got := exitOf(t, err); got != 20 {
		t.Errorf("exit = %d, want 20; err=%v", got, err)
	}
	if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
		t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
	}
}

func TestRun_nonObjectBody_exit2_noNetwork(t *testing.T) {
	for _, body := range []string{`[]`, `null`, `"config"`, `42`, `true`} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s dryRun=%v", body, dryRun), func(t *testing.T) {
				fake := newFake()
				rc := newRC(t, fake)
				rc.Stdin = strings.NewReader(" " + body + "\n")
				_, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", DryRun: dryRun})
				if got := exitOf(t, err); got != 2 {
					t.Errorf("exit = %d, want 2; err=%v", got, err)
				}
				if !strings.Contains(err.Error(), "JSON object") {
					t.Errorf("error should name the expected JSON object: %v", err)
				}
				if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
					t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
				}
			})
		}
	}
}

func TestRun_dryRun_noNetwork_noConfirm(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	var stderr bytes.Buffer
	rc.Stderr = &stderr

	r, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: writeJSON(t, `{"deviceGroups":[]}`), DryRun: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
		t.Errorf("dry-run must make no network call; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
	}
	if strings.Contains(stderr.String(), "✓") {
		t.Errorf("dry-run emitted a ✓; stderr=%q", stderr.String())
	}
	var view struct {
		DryRun bool `json:"dryRun"`
	}
	var out bytes.Buffer
	_ = r.Renderers().JSON(&out)
	if err := json.Unmarshal(out.Bytes(), &view); err != nil || !view.DryRun {
		t.Errorf("dry-run json = %s (err %v), want dryRun:true", out.String(), err)
	}
}

func TestRun_stdinBody(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	rc.Stdin = strings.NewReader(`{"deviceGroups":[{"name":"x"}]}`)
	if _, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(fake.Calls()) == 0 {
		t.Error("stdin body should have been posted")
	}
}

func TestRun_missingPackage_exit2(t *testing.T) {
	fake := newFake()
	rc := newRC(t, fake)
	_, err := createcmd.Run(rc, createcmd.Input{File: writeJSON(t, `{"deviceGroups":[]}`)})
	if got := exitOf(t, err); got != 2 {
		t.Errorf("exit = %d, want 2; err=%v", got, err)
	}
	if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
		t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
	}
}

func TestNewCommand_flags(t *testing.T) {
	cmd := createcmd.NewCommand(kernel.Boot{})
	for _, n := range []string{"package", "file", "allow-unknown-devices", "dry-run", "output"} {
		if cmd.Flags().Lookup(n) == nil {
			t.Errorf("missing --%s", n)
		}
	}
}
