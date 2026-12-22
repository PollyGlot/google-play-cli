package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestReleasesGate_readonlyRefusesTheLiveRunAndAllowsTheDryRun(t *testing.T) {
	t.Setenv(kernel.EnvReadonly, "1")
	t.Setenv(resolver.EnvAccount, "")
	t.Setenv(resolver.EnvServiceAccount, string(testkit.ServiceAccountJSON(t)))
	gate := []string{"releases", "gate", "--package", examplePackage, "--track", "production", "--steps", "1,5,20,50,100"}

	live := exampleFake(exampleWorld{track: defaultWorld.track, vitals: true})
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: live})
	if _, code, err := runLikeMainCtx(t, ctx, append(gate, "--confirm")...); code != 4 {
		t.Fatalf("live run under %s: exit %d (%v), want 4", kernel.EnvReadonly, code, err)
	}
	if len(live.Calls()) != 0 {
		t.Errorf("live run under %s reached Play: %v", kernel.EnvReadonly, live.Calls())
	}

	dry := exampleFake(exampleWorld{track: defaultWorld.track, vitals: true})
	ctx = context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: dry})
	if _, code, err := runLikeMainCtx(t, ctx, append(gate, "--dry-run", "--output", "json")...); code != 0 {
		t.Fatalf("dry run under %s: exit %d (%v), want 0", kernel.EnvReadonly, code, err)
	}
	if len(dry.Calls()) == 0 {
		t.Errorf("dry run under %s read nothing: it must read the track and the vitals", kernel.EnvReadonly)
	}
	for _, c := range dry.Calls() {
		if c.Method == http.MethodPut || strings.HasSuffix(c.Path, ":commit") {
			t.Errorf("dry run under %s wrote: %s %s", kernel.EnvReadonly, c.Method, c.Path)
		}
	}
}
