package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/apps/registry"
	"github.com/PollyGlot/google-play-cli/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/internal/config"
	"github.com/PollyGlot/google-play-cli/internal/exit"
	"github.com/PollyGlot/google-play-cli/internal/kernel"
	"github.com/PollyGlot/google-play-cli/internal/output"
)

func runAppsRemove(t *testing.T, cfgPath string, stdout, stderr *bytes.Buffer, args ...string) error {
	t.Helper()
	t.Setenv(output.EnvDefaultOutput, "")
	root := newRootCmd(kernel.Boot{
		Stdout:       stdout,
		Stderr:       stderr,
		ConfigPath:   cfgPath,
		KeystoreRoot: filepath.Join(filepath.Dir(cfgPath), "accounts"),
	})
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(append([]string{"apps", "remove"}, args...))
	return root.Execute()
}

func seedAppsRemoveGlobal(t *testing.T, packages []string) string {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	g := &config.Global{Accounts: []config.Account{
		{Name: "playci", Active: true, Packages: packages},
	}}
	if err := g.Save(context.Background(), config.OSFS{}, cfgPath); err != nil {
		t.Fatalf("seed Save: %v", err)
	}
	return cfgPath
}

func TestAppsRemove_rootPersistentFlags_accepted(t *testing.T) {
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, "")
	cfgPath := seedAppsRemoveGlobal(t, nil)
	for _, flag := range []string{
		"--service-account=foo",
		"--account=foo",
		"--verbose",
		"--timeout=30s",
		"--retry=1",
	} {
		t.Run(flag, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := runAppsRemove(t, cfgPath, &stdout, &stderr, flag, "com.example.app")
			if err != nil && exit.For(err) == 2 {
				t.Errorf("apps remove rejected root persistent flag %s as misuse: %v", flag, err)
			}
		})
	}
}

func TestAppsRemove_zeroArgs_isRejectedByExactArgs(t *testing.T) {
	cfgPath := seedAppsRemoveGlobal(t, []string{"com.example.app"})
	var stdout, stderr bytes.Buffer
	err := runAppsRemove(t, cfgPath, &stdout, &stderr)
	if err == nil {
		t.Fatal("Execute: expected error for missing positional arg, got nil")
	}
	if !strings.Contains(err.Error(), "missing <package>") {
		t.Errorf("error should name the missing positional; got %q", err.Error())
	}
	if got := exit.For(err); got != 2 {
		t.Errorf("exit.For = %d, want 2 (CLI misuse); err=%v", got, err)
	}
}

func TestAppsRemove_extraArgs_isRejectedByExactArgs(t *testing.T) {
	cfgPath := seedAppsRemoveGlobal(t, []string{"com.example.app"})
	var stdout, stderr bytes.Buffer
	err := runAppsRemove(t, cfgPath, &stdout, &stderr, "com.example.app", "com.example.other")
	if err == nil {
		t.Fatal("Execute: expected error for too many positional args, got nil")
	}
	if got := exit.For(err); got != 2 {
		t.Errorf("exit.For = %d, want 2 (CLI misuse); err=%v", got, err)
	}
}

func TestAppsRemove_malformedInlineCredential_exits10NoMutation(t *testing.T) {
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, "{ not valid json")
	cfgPath := seedAppsRemoveGlobal(t, []string{"com.cascade.app"})
	var stdout, stderr bytes.Buffer

	err := runAppsRemove(t, cfgPath, &stdout, &stderr, "com.cascade.app")
	if err == nil {
		t.Fatal("apps remove with a malformed inline credential = nil, want exit 10")
	}
	if got := exit.For(err); got != 10 {
		t.Errorf("exit.For = %d, want 10; err=%v", got, err)
	}
	if !strings.Contains(err.Error(), "could not read credential") {
		t.Errorf("error should name the real cause; got %q", err.Error())
	}
	if !strings.Contains(err.Error(), "invalid character") {
		t.Errorf("error should preserve the underlying JSON parse cause; got %q", err.Error())
	}
	if out := stdout.String(); !strings.Contains(out, `"exitCode": 10`) {
		t.Errorf("json hard-error path should emit the exit-10 error envelope; got %q", out)
	}
	g, lerr := config.LoadGlobalOrEmpty(context.Background(), config.OSFS{}, cfgPath)
	if lerr != nil {
		t.Fatalf("reload: %v", lerr)
	}
	if !registry.Has(g.Accounts, "playci", "com.cascade.app") {
		t.Error("a malformed inline credential must not mutate the cascade Account's registry")
	}
}
