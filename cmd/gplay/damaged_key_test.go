package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/keystore"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/v2/internal/config"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func damagedKeys(t *testing.T) map[string]string {
	t.Helper()
	good := string(testkit.PrivateKeyPEM(t))
	block, _ := pem.Decode([]byte(good))
	pkix, err := x509.MarshalPKIXPublicKey(&testkit.RSAKey(t).PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(blockType string, der []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
	}
	return map[string]string{
		"cut before the footer":   good[:len(good)/2],
		"cut inside the body":     encode("PRIVATE KEY", block.Bytes[:len(block.Bytes)/2]),
		"public key":              encode("PUBLIC KEY", pkix),
		"certificate":             string(testkit.CertificatePEM(t)),
		"key under another label": encode("CERTIFICATE", block.Bytes),
		"elliptic curve key":      encode("PRIVATE KEY", ec),
		"escaped newlines":        strings.ReplaceAll(good, "\n", `\n`),
		"empty":                   "",
		"blank":                   " \n",
	}
}

func serviceAccountWithKey(t *testing.T, key string) string {
	t.Helper()
	var sa map[string]string
	if err := json.Unmarshal(testkit.ServiceAccountJSON(t), &sa); err != nil {
		t.Fatal(err)
	}
	sa["private_key"] = key
	raw, err := json.Marshal(sa)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func seedStoredAccount(t *testing.T, boot kernel.Boot, saJSON string) {
	t.Helper()
	if err := keystore.NewFileBackend(boot.KeystoreRoot).Save("ci", []byte(saJSON)); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Global{}
	cfg.AddAccount("ci")
	if err := cfg.SetActive("ci"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(config.OSFS{}, boot.ConfigPath); err != nil {
		t.Fatal(err)
	}
}

func damagedKeyBoot(t *testing.T) kernel.Boot {
	t.Helper()
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, "")
	dir := t.TempDir()
	return kernel.Boot{
		ConfigPath:   filepath.Join(dir, "config.json"),
		KeystoreRoot: filepath.Join(dir, "accounts"),
		Keyring:      noKeyring{},
	}
}

func runOffline(t *testing.T, boot kernel.Boot, args ...string) (string, string, error) {
	t.Helper()
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{
		Transport: testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			t.Errorf("unexpected request %s %s", req.Method, req.URL)
			return testkit.Response(http.StatusInternalServerError, ""), nil
		}),
	})
	var stdout, stderr bytes.Buffer
	root := newRootCmd(boot)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	err := root.ExecuteContext(ctx)
	return stdout.String(), stderr.String(), err
}

func assertDamagedKeyMessage(t *testing.T, key, text string) {
	t.Helper()
	for _, want := range []string{"damaged", "copy the whole", "JSON file again"} {
		if !strings.Contains(text, want) {
			t.Errorf("message lacks %q:\n%s", want, text)
		}
	}
	for i := 0; i+12 <= len(key); i++ {
		if strings.Contains(text, key[i:i+12]) {
			t.Fatalf("message echoes key material:\n%s", text)
		}
	}
}

func TestDamagedKey_isRefusedBeforeAnyRequest(t *testing.T) {
	command := []string{"tracks", "list", "--package", "com.example.app", "--output", "json"}
	sources := map[string]func(t *testing.T, boot kernel.Boot, saJSON string) []string{
		"flag file": func(t *testing.T, _ kernel.Boot, saJSON string) []string {
			t.Helper()
			path := filepath.Join(t.TempDir(), "sa.json")
			if err := os.WriteFile(path, []byte(saJSON), 0o600); err != nil {
				t.Fatal(err)
			}
			return []string{"--service-account", path}
		},
		"flag inline": func(_ *testing.T, _ kernel.Boot, saJSON string) []string {
			return []string{"--service-account", saJSON}
		},
		"environment": func(t *testing.T, _ kernel.Boot, saJSON string) []string {
			t.Helper()
			t.Setenv(resolver.EnvServiceAccount, saJSON)
			return nil
		},
		"stored Account": func(t *testing.T, boot kernel.Boot, saJSON string) []string {
			t.Helper()
			seedStoredAccount(t, boot, saJSON)
			return nil
		},
	}
	for damage, key := range damagedKeys(t) {
		for source, provide := range sources {
			t.Run(damage+"/"+source, func(t *testing.T) {
				boot := damagedKeyBoot(t)
				extra := provide(t, boot, serviceAccountWithKey(t, key))
				stdout, stderr, err := runOffline(t, boot, append(append([]string{}, command...), extra...)...)
				if err == nil {
					t.Fatal("expected an error")
				}
				if got := exit.For(err); got != 10 {
					t.Errorf("exit = %d, want 10; err=%v", got, err)
				}
				var env struct {
					Error struct {
						Code      string `json:"code"`
						ExitCode  int    `json:"exitCode"`
						Retryable bool   `json:"retryable"`
						Message   string `json:"message"`
					} `json:"error"`
				}
				if err := json.Unmarshal([]byte(stdout), &env); err != nil {
					t.Fatalf("stdout is not an error envelope: %v\n%s", err, stdout)
				}
				if env.Error.Code != string(exit.CodeAuthFailed) || env.Error.ExitCode != 10 || env.Error.Retryable {
					t.Errorf("envelope = %+v, want AUTH_FAILED, exitCode 10, not retryable", env.Error)
				}
				assertDamagedKeyMessage(t, key, env.Error.Message+stderr+err.Error())
			})
		}
	}
}

func TestDamagedKey_loginRefusesAndStoresNothing(t *testing.T) {
	for damage, key := range damagedKeys(t) {
		t.Run(damage, func(t *testing.T) {
			boot := damagedKeyBoot(t)
			stdout, stderr, err := runOffline(t, boot, "auth", "login", "--service-account", serviceAccountWithKey(t, key))
			if got := exit.For(err); got != 10 {
				t.Fatalf("exit = %d, want 10; err=%v", got, err)
			}
			assertDamagedKeyMessage(t, key, stdout+stderr+err.Error())
			for _, path := range []string{boot.ConfigPath, boot.KeystoreRoot} {
				if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
					t.Errorf("login wrote %s (stat error %v)", path, statErr)
				}
			}
		})
	}
}

func TestDamagedKey_storedAccountCanStillBeListedAndRemoved(t *testing.T) {
	boot := damagedKeyBoot(t)
	seedStoredAccount(t, boot, serviceAccountWithKey(t, damagedKeys(t)["cut before the footer"]))

	stdout, _, err := runOffline(t, boot, "auth", "list", "--output", "json")
	if err != nil || !strings.Contains(stdout, `"ci"`) {
		t.Fatalf("auth list: err=%v stdout=%s", err, stdout)
	}
	if _, _, err := runOffline(t, boot, "auth", "logout", "ci", "--confirm"); err != nil {
		t.Fatalf("auth logout: %v", err)
	}
	stdout, _, err = runOffline(t, boot, "auth", "list", "--output", "json")
	if err != nil || strings.Contains(stdout, `"ci"`) {
		t.Errorf("auth list after logout: err=%v stdout=%s", err, stdout)
	}
	if _, err := keystore.NewFileBackend(boot.KeystoreRoot).Load("ci"); err == nil {
		t.Error("the damaged credential is still stored after logout")
	}
}
