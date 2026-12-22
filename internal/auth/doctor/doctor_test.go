package doctor_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/doctor"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
	"github.com/PollyGlot/google-play-cli/v2/internal/transport"
)

func scopeWired(rt http.RoundTripper) (*http.Client, *transport.ScopeObserver) {
	wrapped, obs := transport.WithScopeObserver(rt)
	return &http.Client{Transport: wrapped}, obs
}

func makeSignedSA(t *testing.T) *serviceaccount.ServiceAccount {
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
		"client_email": "ci@test-proj.iam.gserviceaccount.com",
		"token_uri":    "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	sa, err := serviceaccount.Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return sa
}

func ctxWithRT(t *testing.T, fn testkit.RoundTripFunc) context.Context {
	t.Helper()
	return context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fn})
}

var validSAJSON = testkit.WithPrivateKey(`{
  "type": "service_account",
  "project_id": "test-proj",
  "private_key": "@PRIVATE_KEY@",
  "client_email": "ci@test-proj.iam.gserviceaccount.com",
  "token_uri": "https://oauth2.googleapis.com/token"
}`)

func mustParseSA(t *testing.T, body string) *serviceaccount.ServiceAccount {
	t.Helper()
	sa, err := serviceaccount.Parse([]byte(body))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return sa
}

func TestRun_emptyChain_returnsEmpty(t *testing.T) {
	results := doctor.Run(context.Background(), nil, nil)
	if len(results) != 0 {
		t.Errorf("Run(ctx, nil, nil) = %v, want empty slice", results)
	}
}

func TestCheckSAJSONValid_happyPath(t *testing.T) {
	sa := mustParseSA(t, validSAJSON)
	results := doctor.Run(context.Background(), sa, nil, doctor.CheckSAJSONValid())

	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if !r.Passed || r.Skipped {
		t.Errorf("result = %+v, want Passed=true Skipped=false", r)
	}
	if r.Name == "" {
		t.Errorf("result.Name is empty")
	}
}

func TestCheckSAJSONValid_nilSA_failsWithHint(t *testing.T) {
	results := doctor.Run(context.Background(), nil, nil, doctor.CheckSAJSONValid())
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("nil sa: Passed=true, want false")
	}
	if r.ExitCode != 10 {
		t.Errorf("ExitCode = %d, want 10", r.ExitCode)
	}
	if r.Hint == "" {
		t.Errorf("Hint is empty; want actionable text")
	}
}

func TestCheckSAJSONValid_eachRequiredFieldMissing(t *testing.T) {
	cases := []struct {
		field  string
		mutate func(sa *serviceaccount.ServiceAccount)
	}{
		{"client_email", func(sa *serviceaccount.ServiceAccount) { sa.ClientEmail = "" }},
		{"private_key", func(sa *serviceaccount.ServiceAccount) { sa.PrivateKey = "" }},
		{"token_uri", func(sa *serviceaccount.ServiceAccount) { sa.TokenURI = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			sa := mustParseSA(t, validSAJSON)
			tc.mutate(sa)
			results := doctor.Run(context.Background(), sa, nil, doctor.CheckSAJSONValid())
			if len(results) != 1 {
				t.Fatalf("results len = %d, want 1", len(results))
			}
			r := results[0]
			if r.Passed {
				t.Errorf("missing %s: Passed=true, want false", tc.field)
			}
			if r.ExitCode != 10 {
				t.Errorf("ExitCode = %d, want 10", r.ExitCode)
			}
			if !strings.Contains(r.Hint, tc.field) {
				t.Errorf("Hint = %q, want to contain %q", r.Hint, tc.field)
			}
		})
	}
}

func TestCheckOAuth2Mint_happyPath(t *testing.T) {
	sa := makeSignedSA(t)
	called := false
	ctx := ctxWithRT(t, func(req *http.Request) (*http.Response, error) {
		called = true
		resp, ok := testkit.TokenResponse(req)
		if !ok {
			t.Errorf("RoundTrip URL = %q", req.URL)
			return nil, errors.New("not the token endpoint")
		}
		return resp, nil
	})

	results := doctor.Run(ctx, sa, nil, doctor.CheckOAuth2Mint())
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	if !called {
		t.Error("token endpoint was not called")
	}
	r := results[0]
	if !r.Passed || r.Skipped {
		t.Errorf("result = %+v, want Passed=true Skipped=false", r)
	}
}

func TestCheckOAuth2Mint_401_failsWithHint(t *testing.T) {
	sa := makeSignedSA(t)
	ctx := ctxWithRT(t, func(req *http.Request) (*http.Response, error) {
		return testkit.Response(http.StatusUnauthorized, `{"error":"invalid_grant","error_description":"signature mismatch"}`), nil
	})

	results := doctor.Run(ctx, sa, nil, doctor.CheckOAuth2Mint())
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("401 mint: Passed=true, want false")
	}
	if r.ExitCode != 10 {
		t.Errorf("ExitCode = %d, want 10", r.ExitCode)
	}
	if !strings.Contains(r.Hint, "has not been revoked") {
		t.Errorf("Hint = %q, want the key advice for a refused exchange", r.Hint)
	}
}

func TestCheckOAuth2Mint_transportError_pointsToNetwork(t *testing.T) {
	for name, cause := range map[string]error{
		"dns":     &net.DNSError{Err: "no such host", Name: "oauth2.googleapis.com", IsNotFound: true},
		"timeout": &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded},
		"tls":     &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := ctxWithRT(t, func(*http.Request) (*http.Response, error) { return nil, cause })

			r := doctor.Run(ctx, makeSignedSA(t), nil, doctor.CheckOAuth2Mint())[0]
			if r.Passed || r.ExitCode != 50 {
				t.Errorf("result = %+v, want a failure with exit 50", r)
			}
			if !strings.Contains(r.Hint, "network") || strings.Contains(r.Hint, "revoked") {
				t.Errorf("Hint = %q, want network advice without the key advice", r.Hint)
			}
		})
	}
}

func TestCheckOAuth2Mint_bodyReadError_pointsToNetwork(t *testing.T) {
	ctx := ctxWithRT(t, func(*http.Request) (*http.Response, error) {
		resp := testkit.Response(http.StatusOK, "")
		resp.Body = io.NopCloser(iotest.ErrReader(&net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}))
		return resp, nil
	})

	r := doctor.Run(ctx, makeSignedSA(t), nil, doctor.CheckOAuth2Mint())[0]
	if r.Passed || r.ExitCode != 50 {
		t.Errorf("result = %+v, want a failure with exit 50", r)
	}
	if !strings.Contains(r.Hint, "network") || strings.Contains(r.Hint, "revoked") {
		t.Errorf("Hint = %q, want network advice without the key advice", r.Hint)
	}
}

func TestCheckOAuth2Mint_unparsableKey_isNotNetwork(t *testing.T) {
	ctx := ctxWithRT(t, func(*http.Request) (*http.Response, error) {
		t.Error("an unparsable key must not reach the token endpoint")
		return nil, errors.New("unreachable")
	})

	sa := mustParseSA(t, validSAJSON)
	sa.PrivateKey = "not a key"
	r := doctor.Run(ctx, sa, nil, doctor.CheckOAuth2Mint())[0]
	if r.Passed || strings.Contains(r.Hint, "network") {
		t.Errorf("result = %+v, want a failure that does not blame the network", r)
	}
}

func TestCheckScope_happyPath_observesAndroidPublisherScope(t *testing.T) {
	sa := makeSignedSA(t)
	var capturedBody string
	rt := testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		capturedBody = string(testkit.ReadBody(req))
		if resp, ok := testkit.TokenResponse(req); ok {
			return resp, nil
		}
		return nil, fmt.Errorf("unexpected request %s %s", req.Method, req.URL)
	})
	hc, obs := scopeWired(rt)

	results := doctor.Run(context.Background(), sa, hc, doctor.CheckScope(obs))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if !r.Passed || r.Skipped {
		t.Errorf("result = %+v, want Passed=true Skipped=false", r)
	}
	if capturedBody == "" {
		t.Error("RoundTripper did not see a request body")
	}
}

func TestCheckScope_wrongRequiredScope_fails(t *testing.T) {
	sa := makeSignedSA(t)
	hc, obs := scopeWired(testkit.NewFake())

	wrongScope := "https://www.googleapis.com/auth/something-else"
	results := doctor.Run(context.Background(), sa, hc, doctor.CheckScope(obs, wrongScope))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("wrong required scope: Passed=true, want false")
	}
	if r.ExitCode != 10 {
		t.Errorf("ExitCode = %d, want 10", r.ExitCode)
	}
	if r.Hint == "" {
		t.Errorf("Hint is empty; want actionable text")
	}
}

func TestRun_stopsOnFirstFailure(t *testing.T) {
	sa := mustParseSA(t, validSAJSON)
	sa.ClientEmail = ""

	ctx := ctxWithRT(t, func(req *http.Request) (*http.Response, error) {
		t.Fatalf("RoundTripper should not be called when check #1 fails; got %s", req.URL)
		return nil, nil
	})

	results := doctor.Run(ctx, sa, nil,
		doctor.CheckSAJSONValid(),
		doctor.CheckOAuth2Mint(),
		doctor.CheckScope(nil),
	)
	if len(results) != 3 {
		t.Fatalf("results len = %d, want 3", len(results))
	}
	if results[0].Passed {
		t.Errorf("check #1 = Passed=true, want false (missing client_email)")
	}
	if results[0].Skipped {
		t.Errorf("check #1 = Skipped=true, want false")
	}
	for i := 1; i < 3; i++ {
		if results[i].Passed {
			t.Errorf("check #%d = Passed=true, want false", i+1)
		}
		if !results[i].Skipped {
			t.Errorf("check #%d = Skipped=false, want true", i+1)
		}
		if results[i].Name == "" {
			t.Errorf("check #%d carries no Name; the runner must propagate it onto Skipped results", i+1)
		}
	}
}

func TestCheckSAJSONValid_jsonRoundTrip(t *testing.T) {
	sa := mustParseSA(t, validSAJSON)
	results := doctor.Run(context.Background(), sa, nil, doctor.CheckSAJSONValid())

	b, err := json.Marshal(results)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var parsed []struct {
		Name     string `json:"name"`
		Passed   bool   `json:"passed"`
		Skipped  bool   `json:"skipped"`
		ExitCode int    `json:"exit_code"`
		Hint     string `json:"hint,omitempty"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatalf("Unmarshal: %v (raw=%s)", err, b)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed len = %d, want 1", len(parsed))
	}
	if parsed[0].Name == "" {
		t.Errorf("name field missing in JSON: %s", b)
	}
}

type packageRT struct {
	t          *testing.T
	tokenCalls int
	insertResp func(req *http.Request) (*http.Response, error)
	deleteResp func(req *http.Request) (*http.Response, error)

	calls []string
}

func (p *packageRT) serve(req *http.Request) (*http.Response, error) {
	p.calls = append(p.calls, req.Method+" "+req.URL.Path)
	if resp, ok := testkit.TokenResponse(req); ok {
		p.tokenCalls++
		return resp, nil
	}
	if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/edits") {
		if p.insertResp == nil {
			p.t.Fatalf("packageRT: unexpected insert call (no handler set): %s %s", req.Method, req.URL)
		}
		return p.insertResp(req)
	}
	if req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "/edits/") {
		if p.deleteResp == nil {
			p.t.Fatalf("packageRT: unexpected delete call (no handler set): %s %s", req.Method, req.URL)
		}
		return p.deleteResp(req)
	}
	p.t.Fatalf("packageRT: unexpected request: %s %s", req.Method, req.URL)
	return nil, nil
}

func insertOK() func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) {
		return testkit.Response(200, `{"id":"edit-xyz","expiryTimeSeconds":"1700000000"}`), nil
	}
}

func deleteOK() func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) {
		return testkit.Response(http.StatusNoContent, ""), nil
	}
}

func TestCheckPackageAccess_happyPath_passes(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t:          t,
		insertResp: insertOK(),
		deleteResp: deleteOK(),
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if !r.Passed || r.Skipped {
		t.Errorf("result = %+v, want Passed=true Skipped=false", r)
	}
	if !strings.Contains(r.Name, "com.example.app") {
		t.Errorf("Name = %q, want to contain package name", r.Name)
	}
}

func TestCheckPackageAccess_happyPath_alwaysCleansUpEdit(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t:          t,
		insertResp: insertOK(),
		deleteResp: deleteOK(),
	}
	ctx := ctxWithRT(t, rt.serve)

	_ = doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))

	sawDelete := false
	for _, c := range rt.calls {
		if strings.HasPrefix(c, "DELETE ") && strings.Contains(c, "/edits/edit-xyz") {
			sawDelete = true
			break
		}
	}
	if !sawDelete {
		t.Errorf("CheckPackageAccess did not DELETE the open Edit; saw calls: %v", rt.calls)
	}
}

func TestCheckPackageAccess_403_returnsExit11AndCanonicalHint(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(403, `{"error":{"code":403,"message":"forbidden"}}`), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("403: Passed=true, want false")
	}
	if r.ExitCode != 11 {
		t.Errorf("ExitCode = %d, want 11", r.ExitCode)
	}
	if !strings.Contains(r.Hint, "Play Console") || !strings.Contains(r.Hint, "Users and permissions") {
		t.Errorf("Hint = %q, want to mention 'Play Console → Users and permissions'", r.Hint)
	}
	if !strings.Contains(r.Hint, "com.example.app") {
		t.Errorf("Hint = %q, want to contain the package name", r.Hint)
	}
	if !strings.Contains(r.Hint, "ci@test-proj.iam.gserviceaccount.com") {
		t.Errorf("Hint = %q, want to contain the SA client_email", r.Hint)
	}
}

func TestCheckPackageAccess_disabledAPI403_namesTheEnablementStep(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(403, testkit.ServiceDisabledBody), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed || r.ExitCode != 11 {
		t.Errorf("Passed=%v ExitCode=%d, want false/11", r.Passed, r.ExitCode)
	}
	for _, want := range []string{"APIs & Services → Library", "enable", "has not been used in project 123456789", "ci@test-proj.iam.gserviceaccount.com"} {
		if !strings.Contains(r.Hint, want) {
			t.Errorf("Hint = %q, want it to contain %q", r.Hint, want)
		}
	}
	if strings.Contains(r.Hint, "Users and permissions") {
		t.Errorf("Hint = %q, sends the user to Play Console for an access they already have", r.Hint)
	}
}

func TestCheckPackageAccess_404_returnsExit30(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(404, `{"error":{"code":404,"message":"not found"}}`), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("404: Passed=true, want false")
	}
	if r.ExitCode != 30 {
		t.Errorf("ExitCode = %d, want 30", r.ExitCode)
	}
	if !strings.Contains(r.Hint, "com.example.app") {
		t.Errorf("Hint = %q, want to contain the package name", r.Hint)
	}
}

func TestCheckPackageAccess_400_returnsExit30(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(400, `{"error":{"code":400,"message":"bad request"}}`), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("400: Passed=true, want false")
	}
	if r.ExitCode != 30 {
		t.Errorf("ExitCode = %d, want 30", r.ExitCode)
	}
}

func TestCheckPackageAccess_5xxOnInsert_returnsExit40(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(503, `{"error":{"code":503,"message":"service unavailable"}}`), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("503: Passed=true, want false")
	}
	if r.ExitCode != 40 {
		t.Errorf("ExitCode = %d, want 40", r.ExitCode)
	}
}

func TestCheckPackageAccess_200InsertThen5xxDelete_returnsExit40(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t:          t,
		insertResp: insertOK(),
		deleteResp: func(*http.Request) (*http.Response, error) {
			return testkit.Response(503, `{"error":{"code":503,"message":"transient"}}`), nil
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("delete 503: Passed=true, want false (cleanup failure is reported)")
	}
	if r.ExitCode != 40 {
		t.Errorf("ExitCode = %d, want 40", r.ExitCode)
	}
	sawDelete := false
	for _, c := range rt.calls {
		if strings.HasPrefix(c, "DELETE ") {
			sawDelete = true
			break
		}
	}
	if !sawDelete {
		t.Errorf("cleanup was not attempted; saw calls: %v", rt.calls)
	}
}

func TestCheckPackageAccess_networkFailureOnInsert_returnsExit50(t *testing.T) {
	sa := makeSignedSA(t)
	rt := &packageRT{
		t: t,
		insertResp: func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: lookup androidpublisher.googleapis.com: no such host")
		},
	}
	ctx := ctxWithRT(t, rt.serve)

	results := doctor.Run(ctx, sa, nil, doctor.CheckPackageAccess("com.example.app"))
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1", len(results))
	}
	r := results[0]
	if r.Passed {
		t.Errorf("network err: Passed=true, want false")
	}
	if r.ExitCode != 50 {
		t.Errorf("ExitCode = %d, want 50", r.ExitCode)
	}
}

func TestCheckPackageAccess_insertExitCodes(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"malformed 2xx body", http.StatusOK, `{"id":`, 30},
		{"2xx body without an Edit ID", http.StatusOK, `{}`, 30},
		{"rate limited", http.StatusTooManyRequests, `{"error":{"code":429,"message":"quota"}}`, 60},
		{"conflict", http.StatusConflict, `{"error":{"code":409,"message":"conflict"}}`, 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &packageRT{
				t: t,
				insertResp: func(*http.Request) (*http.Response, error) {
					return testkit.Response(tc.status, tc.body), nil
				},
			}
			results := doctor.Run(ctxWithRT(t, rt.serve), makeSignedSA(t), nil, doctor.CheckPackageAccess("com.example.app"))
			if len(results) != 1 || results[0].Passed || results[0].ExitCode != tc.want {
				t.Errorf("results = %+v, want one failed check with exit %d", results, tc.want)
			}
		})
	}
}
