package enroll_test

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
	"sync"
	"testing"

	"golang.org/x/oauth2"

	enrollcmd "github.com/PollyGlot/google-play-cli/v2/commands/signing/enroll"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const enrollBody = `{"signingCertificate":{"certificateHashMd5":"AA:BB","certificateHashSha1":"CC:DD","certificateHashSha256":"EE:FF"},"uploadCertificate":{"certificateHashSha256":"11:22"}}`

const kmsKey = "projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1"

type rt struct {
	mu     sync.Mutex
	calls  []string
	url    string
	method string
	body   []byte
	resp   string
}

func (r *rt) serve(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if resp, ok := testkit.TokenResponse(req); ok {
		r.calls = append(r.calls, "POST /token")
		return resp, nil
	}
	r.calls = append(r.calls, req.Method+" "+req.URL.Path)
	r.url = req.URL.String()
	r.method = req.Method
	if req.Body != nil {
		r.body = testkit.ReadBody(req)
	}
	body := r.resp
	if body == "" {
		body = enrollBody
	}
	return testkit.Response(http.StatusOK, body), nil
}

func saJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, _ := json.Marshal(map[string]any{"type": "service_account", "project_id": "p", "private_key": string(pemBytes), "client_email": "ci@p.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token"})
	return raw
}

func newRC(t *testing.T, transport http.RoundTripper, format output.Format) (*kernel.RunContext, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(saJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: transport})
	var stdout bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &stdout}, kernel.Inputs{Format: format})
	rc.Account = sa
	return rc, &stdout
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func certPEM(t *testing.T) string {
	t.Helper()
	return string(testkit.CertificatePEM(t))
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) {
		t.Fatalf("err %v carries no exit code", err)
	}
	return c.ExitCode()
}

func render(t *testing.T, r output.Renderable, format output.Format) string {
	t.Helper()
	var buf bytes.Buffer
	if err := output.Render(&buf, format, r.Renderers()); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return buf.String()
}

func TestRun_invalidKmsKey_exit2_noNetwork(t *testing.T) {
	for _, key := range []string{
		"invalid",
		"projects/p/cryptoKeyVersions/1",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/",
		"projects//locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1",
		"/projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1",
		kmsKey + "/extra",
		" " + kmsKey,
		kmsKey + " ",
		kmsKey + "\n",
		"projects/p/locations/global/keyRings/r r/cryptoKeys/k/cryptoKeyVersions/1",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/one",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/0",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/01",
		"projects/*/locations/*/keyRings/*/cryptoKeys/*/cryptoKeyVersions/*",
		"projects/*/locations/*/keyRings/*/cryptoKeys/*/cryptoKeyVersions/1",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k?x=1/cryptoKeyVersions/1",
		"projects/p/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1?x=1",
		"projects/p\u00a0/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1",
		"projects/../locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/1",
		"projects/p/locations/global/keyRings/bad!ring/cryptoKeys/k/cryptoKeyVersions/1",
	} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%q dryRun=%v", key, dryRun), func(t *testing.T) {
				r := &rt{}
				rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
				_, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: key, Confirm: !dryRun, DryRun: dryRun})
				if got := exitCode(t, err); got != 2 {
					t.Errorf("exit = %d, want 2; err=%v", got, err)
				}
				if !strings.Contains(err.Error(), "projects/*/locations/*/keyRings/*/cryptoKeys/*/cryptoKeyVersions/*") {
					t.Errorf("error must name the expected shape: %v", err)
				}
				if len(r.calls) != 0 {
					t.Errorf("must not reach the network; calls=%v", r.calls)
				}
			})
		}
	}
}

func TestRun_validKmsKey_acceptedInDryRun(t *testing.T) {
	for _, key := range []string{
		"projects/example.com:proj/locations/us-east1/keyRings/r/cryptoKeys/k/cryptoKeyVersions/12",
		"projects/my-project-123/locations/europe-west1/keyRings/Ring_1-a/cryptoKeys/Key-2_b/cryptoKeyVersions/1",
		"projects/123456789012/locations/global/keyRings/r/cryptoKeys/k/cryptoKeyVersions/3",
	} {
		t.Run(key, func(t *testing.T) {
			r := &rt{}
			rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
			if _, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: key, DryRun: true}); err != nil {
				t.Errorf("Run: %v", err)
			}
		})
	}
}

func TestRun_missingConfirm_exit3_noNetwork(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
	_, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: kmsKey})
	if got := exitCode(t, err); got != 3 {
		t.Errorf("exit = %d, want 3", got)
	}
	if !strings.Contains(err.Error(), "--confirm") {
		t.Errorf("error must name the flag: %v", err)
	}
	if len(r.calls) != 0 {
		t.Errorf("must not reach the network without --confirm; calls=%v", r.calls)
	}
}

func TestRun_dryRun_previewsWithoutHTTP(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
	got, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: kmsKey, DryRun: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(r.calls) != 0 {
		t.Errorf("--dry-run must not reach the network; calls=%v", r.calls)
	}
	out := render(t, got, output.FormatJSON)
	for _, want := range []string{`"dryRun": true`, `"action": "enroll"`, `"confirm"`} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run json missing %q:\n%s", want, out)
		}
	}
}

func TestRun_existingApp_postsEnrollExistingApp(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
	got, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: kmsKey, Confirm: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if r.method != http.MethodPost {
		t.Errorf("method = %q, want POST", r.method)
	}
	if !strings.HasSuffix(r.url, "/applications/com.example.app/appSigning:enrollApp") {
		t.Errorf("url %q should hit appSigning:enrollApp", r.url)
	}
	var body map[string]any
	if err := json.Unmarshal(r.body, &body); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := body["enrollNewApp"]; ok {
		t.Errorf("existing-app enroll must not set enrollNewApp: %s", r.body)
	}
	existing, ok := body["enrollExistingApp"].(map[string]any)
	if !ok {
		t.Fatalf("missing enrollExistingApp: %s", r.body)
	}
	key, _ := existing["cloudKmsKey"].(map[string]any)
	if key["cryptoKeyVersionResource"] != kmsKey {
		t.Errorf("cloudKmsKey = %v, want the --kms-key resource", existing["cloudKmsKey"])
	}
	if out := render(t, got, output.FormatJSON); strings.TrimSpace(out) != enrollBody {
		t.Errorf("--output json must mirror the API response verbatim (ADR-0003):\n%s", out)
	}
}

func TestRun_newApp_postsEnrollNewApp_base64Cert(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
	certPath := writeFile(t, "kms.pem", certPEM(t))
	uploadPath := writeFile(t, "upload.pem", certPEM(t)+certPEM(t))
	_, err := enrollcmd.Run(rc, enrollcmd.Input{
		Package: "com.example.app", KmsKey: kmsKey, NewApp: true,
		KmsCert: certPath, UploadCert: uploadPath, Confirm: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var body struct {
		EnrollNewApp *struct {
			CloudKmsKeyAndCert struct {
				CloudKmsKey    struct{ CryptoKeyVersionResource string }
				PemCertificate []byte
			}
		}
		EnrollExistingApp    *json.RawMessage
		PemUploadCertificate []byte
	}
	if err := json.Unmarshal(r.body, &body); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if body.EnrollExistingApp != nil {
		t.Errorf("--new-app must not set enrollExistingApp: %s", r.body)
	}
	if body.EnrollNewApp == nil {
		t.Fatalf("--new-app must set enrollNewApp: %s", r.body)
	}
	if got := string(body.EnrollNewApp.CloudKmsKeyAndCert.PemCertificate); got != certPEM(t) {
		t.Errorf("pemCertificate decodes to %q, want the file's bytes", got)
	}
	if got := string(body.PemUploadCertificate); got != certPEM(t)+certPEM(t) {
		t.Errorf("pemUploadCertificate decodes to %q, want the upload file's bytes", got)
	}
}

func TestRun_flagCombinations_areUsageErrors(t *testing.T) {
	certPath := writeFile(t, "kms.pem", certPEM(t))
	cases := []struct {
		name string
		in   enrollcmd.Input
		want string
	}{
		{"new-app without cert", enrollcmd.Input{Package: "p", KmsKey: kmsKey, NewApp: true, Confirm: true}, "--kms-cert"},
		{"cert without new-app", enrollcmd.Input{Package: "p", KmsKey: kmsKey, KmsCert: certPath, Confirm: true}, "--new-app"},
		{"no kms key", enrollcmd.Input{Package: "p", Confirm: true}, "--kms-key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &rt{}
			rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
			_, err := enrollcmd.Run(rc, tc.in)
			if got := exitCode(t, err); got != 2 {
				t.Errorf("exit = %d, want 2 (%v)", got, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v should name %s", err, tc.want)
			}
			if len(r.calls) != 0 {
				t.Errorf("a client-side error must not reach the network; calls=%v", r.calls)
			}
		})
	}
}

func TestRun_nonPEMCert_isUsageError(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
	bad := writeFile(t, "cert.der", "not a pem file")
	_, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "p", KmsKey: kmsKey, NewApp: true, KmsCert: bad, Confirm: true})
	if got := exitCode(t, err); got != 2 {
		t.Errorf("exit = %d, want 2 (%v)", got, err)
	}
	if len(r.calls) != 0 {
		t.Errorf("must not reach the network; calls=%v", r.calls)
	}
}

func TestRun_privateKeyOrServiceAccountAsCert_refusedEvenInDryRun(t *testing.T) {
	for name, content := range map[string]string{
		"key.pem":  string(testkit.PrivateKeyPEM(t)),
		"sa.json":  string(testkit.ServiceAccountJSON(t)),
		"both.pem": string(testkit.PrivateKeyPEM(t)) + certPEM(t),
	} {
		t.Run(name, func(t *testing.T) {
			r := &rt{}
			rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatJSON)
			_, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "p", KmsKey: kmsKey, UploadCert: writeFile(t, name, content), DryRun: true})
			if got := exitCode(t, err); got != 2 {
				t.Errorf("exit = %d, want 2 (%v)", got, err)
			}
			if len(r.calls) != 0 {
				t.Errorf("must not reach the network; calls=%v", r.calls)
			}
		})
	}
}

func TestRun_tablePrintsCertificateHashes(t *testing.T) {
	r := &rt{}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatTable)
	got, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: kmsKey, Confirm: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	out := render(t, got, output.FormatTable)
	for _, want := range []string{"CERTIFICATE", "SHA256", "signing", "EE:FF", "upload", "11:22"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestRun_noUploadCertificate_omitsTheRow(t *testing.T) {
	r := &rt{resp: `{"signingCertificate":{"certificateHashSha256":"EE:FF"}}`}
	rc, _ := newRC(t, testkit.RoundTripFunc(r.serve), output.FormatTable)
	got, err := enrollcmd.Run(rc, enrollcmd.Input{Package: "com.example.app", KmsKey: kmsKey, Confirm: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out := render(t, got, output.FormatTable); strings.Contains(out, "upload") {
		t.Errorf("no uploadCertificate in the response, so no upload row:\n%s", out)
	}
}

func TestNewCommand_helpNamesTheApiOnlyBoundary(t *testing.T) {
	long := enrollcmd.NewCommand(kernel.Boot{}).Long
	for _, want := range []string{
		"NOT standard Play App Signing enrollment",
		"CANNOT be done through the API",
		"Cloud KMS",
		"https://support.google.com/googleplay/android-developer/answer/9842756",
	} {
		if !strings.Contains(long, want) {
			t.Errorf("--help must mention %q:\n%s", want, long)
		}
	}
}
