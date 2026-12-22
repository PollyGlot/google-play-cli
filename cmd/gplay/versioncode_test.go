package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func versionCodeFake() *testkit.Fake {
	return testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		switch {
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			return http.StatusOK, `{"id":"e1"}`, true
		case c.Method == http.MethodDelete:
			return http.StatusNoContent, "", true
		case strings.HasSuffix(c.Path, "/tracks"):
			return http.StatusOK, `{"tracks":[{"track":"beta","releases":[{"status":"halted","versionCodes":["42"]}]}]}`, true
		case c.Method == http.MethodGet:
			return http.StatusOK, `{}`, true
		}
		return 0, "", false
	})
}

func TestVersionCodeNext_defaultPrintsBareIntegerWhateverTheAutoFormat(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv(output.EnvDefaultOutput, "json")
	t.Setenv(kernel.EnvReadonly, "1")
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, string(testkit.ServiceAccountJSON(t)))
	fake := versionCodeFake()
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})

	stdout, code, err := runLikeMainCtx(t, ctx, "releases", "version-code", "next", "--package", "com.example.app")
	if code != 0 || err != nil {
		t.Fatalf("exit %d, err %v: a read must run under %s", code, err, kernel.EnvReadonly)
	}
	if stdout != "43\n" {
		t.Errorf("stdout = %q, want the bare integer for $(...)", stdout)
	}

	stdout, code, _ = runLikeMainCtx(t, ctx, "releases", "version-code", "next", "--package", "com.example.app", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"nextVersionCode": 43`) {
		t.Errorf("--output json: exit %d, stdout %s", code, stdout)
	}
}

func TestVersionCodeNext_failureLeavesStdoutEmptyAndKeepsTheExitCode(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv(output.EnvDefaultOutput, "")
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, "")

	stdout, code, _ := runLikeMain(t, "releases", "version-code", "next", "--package", "com.example.app")
	if code == 0 {
		t.Fatal("exit 0 with no credential")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing a $(...) could capture as a versionCode", stdout)
	}

	stdout, jsonCode, _ := runLikeMain(t, "releases", "version-code", "next", "--package", "com.example.app", "--output", "json")
	if d := envelopeOf(t, stdout); d.ExitCode != code || jsonCode != code {
		t.Errorf("--output json envelope exitCode %d, process %d, want %d", d.ExitCode, jsonCode, code)
	}
}
