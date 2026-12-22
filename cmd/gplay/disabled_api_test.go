package main

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func runAgainst403(t *testing.T, body string) (stdout, stderr string, code int) {
	t.Helper()
	home := t.TempDir()
	t.Chdir(t.TempDir())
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
	args := []string{"tracks", "list", "--package", "com.example.app", "--output", "json"}
	root := newRootCmd(kernel.Boot{
		Stdout:       &out,
		Stderr:       &errOut,
		ConfigPath:   filepath.Join(home, "config.json"),
		KeystoreRoot: filepath.Join(home, "accounts"),
	})
	root.SetOut(&out)
	root.SetErr(&errOut)
	kernel.SetArgs(root, args)
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient,
		&http.Client{Transport: testkit.NewFake(testkit.Any(http.StatusForbidden, body))})
	code = execute(ctx, root, &errOut, func(err error) {
		writeFailureEnvelope(&out, out.Len() > 0, root, args, err)
	})
	return out.String(), errOut.String(), code
}

func TestDisabledAPI_403_toldToEnableTheAPI(t *testing.T) {
	stdout, stderr, code := runAgainst403(t, testkit.ServiceDisabledBody)
	if code != 11 {
		t.Fatalf("exit = %d, want 11 (a 403 keeps its exit code); stderr:\n%s", code, stderr)
	}
	d := envelopeOf(t, stdout)
	if d.Code != string(exit.CodeAPIDisabled) || d.ExitCode != 11 {
		t.Errorf("envelope code/exitCode = %s/%d, want %s/11", d.Code, d.ExitCode, exit.CodeAPIDisabled)
	}
	for _, msg := range []string{stderr, d.Message} {
		if !strings.Contains(msg, "APIs & Services → Library") || !strings.Contains(msg, "has not been used in project 123456789") {
			t.Errorf("message = %q, want the enablement step and Google's message", msg)
		}
		if strings.Contains(msg, "Users and permissions") {
			t.Errorf("message = %q, sends the user to Play Console for an access they already have", msg)
		}
	}
}

func TestNotInvited_403_keepsTheGrantAccessHint(t *testing.T) {
	stdout, stderr, code := runAgainst403(t, `{"error":{"code":403,"message":"The caller does not have permission","errors":[{"reason":"forbidden"}],"status":"PERMISSION_DENIED"}}`)
	if code != 11 {
		t.Fatalf("exit = %d, want 11; stderr:\n%s", code, stderr)
	}
	d := envelopeOf(t, stdout)
	if d.Code != string(exit.CodePermissionDenied) {
		t.Errorf("envelope code = %s, want %s", d.Code, exit.CodePermissionDenied)
	}
	if !strings.Contains(stderr, "Users and permissions") || strings.Contains(stderr, "APIs & Services") {
		t.Errorf("stderr = %q, want only the Play Console grant hint", stderr)
	}
}
