package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func runAgainst(t *testing.T, rt http.RoundTripper, args ...string) (d output.ErrorDetail, stderr string, code int) {
	t.Helper()
	home := t.TempDir()
	for k, v := range map[string]string{
		"HOME":                     home,
		"XDG_CONFIG_HOME":          filepath.Join(home, ".config"),
		resolver.EnvAccount:        "",
		resolver.EnvServiceAccount: string(testkit.ServiceAccountJSON(t)),
		"GPLAY_DEFAULT_OUTPUT":     "",
	} {
		t.Setenv(k, v)
	}
	var out, errOut bytes.Buffer
	args = append(args, "--output", "json")
	root := newRootCmd(kernel.Boot{
		Stdout:       &out,
		Stderr:       &errOut,
		ConfigPath:   filepath.Join(home, "config.json"),
		KeystoreRoot: filepath.Join(home, "accounts"),
	})
	root.SetOut(&out)
	root.SetErr(&errOut)
	kernel.SetArgs(root, args)
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	code = execute(ctx, root, &errOut, func(err error) {
		writeFailureEnvelope(&out, out.Len() > 0, root, args, err)
	})
	return envelopeOf(t, out.String()), errOut.String(), code
}

func afterToken(serve func(*http.Request) (*http.Response, error)) http.RoundTripper {
	return testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if resp, ok := testkit.TokenResponse(req); ok {
			return resp, nil
		}
		return serve(req)
	})
}

func TestOrdersRefund_failureEnvelope(t *testing.T) {
	status := func(code int) func(*http.Request) (*http.Response, error) {
		return func(*http.Request) (*http.Response, error) {
			return testkit.Response(code, `{"error":{"message":"The service is currently unavailable."}}`), nil
		}
	}
	fail := func(err error) func(*http.Request) (*http.Response, error) {
		return func(*http.Request) (*http.Response, error) { return nil, err }
	}
	dial := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}
	dns := &net.DNSError{Err: "no such host", Name: "oauth2.googleapis.com"}
	cases := []struct {
		name      string
		rt        http.RoundTripper
		code      string
		exitCode  int
		retryable bool
	}{
		{"503", afterToken(status(503)), "WRITE_OUTCOME_UNKNOWN", 40, false},
		{"reset", afterToken(fail(&net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")})), "WRITE_OUTCOME_UNKNOWN", 50, false},
		{"timeout", afterToken(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}), "WRITE_OUTCOME_UNKNOWN", 50, false},
		{"429", afterToken(status(429)), "RATE_LIMIT_EXCEEDED", 60, true},
		{"refused", afterToken(fail(dial)), "NETWORK_ERROR", 50, true},
		{"DNS", afterToken(fail(dns)), "NETWORK_ERROR", 50, true},
		{"token endpoint unreachable", testkit.RoundTripFunc(fail(dns)), "NETWORK_ERROR", 50, true},
		{"token endpoint 503", testkit.RoundTripFunc(status(503)), "NETWORK_ERROR", 50, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, stderr, code := runAgainst(t, tc.rt, "orders", "refund", "GPA.1", "--package", "com.example.app", "--confirm", "--timeout", "200ms")
			if d.Code != tc.code || d.Retryable != tc.retryable || d.ExitCode != tc.exitCode || code != tc.exitCode {
				t.Errorf("envelope = %s retryable=%v exit=%d (process %d), want %s retryable=%v exit=%d",
					d.Code, d.Retryable, d.ExitCode, code, tc.code, tc.retryable, tc.exitCode)
			}
			for _, msg := range []string{d.Message, stderr} {
				if strings.Contains(msg, "`gplay orders view`") == tc.retryable {
					t.Errorf("message %q: names `gplay orders view` = %v, want %v", msg, tc.retryable, !tc.retryable)
				}
			}
			if d.Operation != "orders.refund" || d.Package != "com.example.app" {
				t.Errorf("operation = %q, package = %q, want them kept", d.Operation, d.Package)
			}
		})
	}
}
