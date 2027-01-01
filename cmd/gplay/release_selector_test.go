package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestRolloutVerbs_emptySelectorNeverFallsBackToTheAutomaticPick(t *testing.T) {
	const two = `{"track":"internal","releases":[` +
		`{"name":"1","status":"completed","versionCodes":["130"]},` +
		`{"name":"2","status":"inProgress","versionCodes":["140"],"userFraction":0.1}]}`
	for _, tc := range []struct {
		name     string
		args     []string
		wantExit int
	}{
		{"no selector", []string{"halt"}, 0},
		{"empty name", []string{"halt", "--release-name", ""}, 60},
		{"zero versionCode", []string{"halt", "--version-code", "0"}, 60},
		{"rollout, empty name", []string{"rollout", "--staged", "0.5", "--release-name", ""}, 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := testkit.NewFake(
				func(c testkit.Call) (int, string, bool) {
					return 200, `{"id":"e1"}`, c.Method == http.MethodPost && c.Path == editsPath
				},
				func(c testkit.Call) (int, string, bool) {
					return 200, two, c.Method == http.MethodGet && c.Path == editsPath+"/e1/tracks/internal"
				},
				func(c testkit.Call) (int, string, bool) {
					return 204, "", c.Method == http.MethodDelete && c.Path == editsPath+"/e1"
				},
			)
			dir := t.TempDir()
			t.Setenv("GPLAY_SERVICE_ACCOUNT", string(testkit.ServiceAccountJSON(t)))
			root := newRootCmd(kernel.Boot{ConfigPath: filepath.Join(dir, "config.json"), KeystoreRoot: filepath.Join(dir, "accounts")})
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs(append(append([]string{"releases"}, tc.args...), "--track", "internal", "--package", "com.example.app", "--plan"))
			err := root.ExecuteContext(context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake}))
			if got := exit.For(err); got != tc.wantExit {
				t.Errorf("exit %d (%v), want %d", got, err, tc.wantExit)
			}
		})
	}
}
