package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

const repoModule = "github.com/PollyGlot/google-play-cli"

func TestPublishedInstall_moduleMajorMatchesTheReleaseManifest(t *testing.T) {
	var manifest map[string]string
	if err := json.Unmarshal(readRepoFile(t, ".release-please-manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	module := declaredModule(t)
	if want := modulePathFor(manifest["."]); module != want {
		t.Errorf("go.mod declares %s, but .release-please-manifest.json is at %q, which needs %s: go install ignores a tag whose major the module path does not carry (docs/adr/0075-module-path-carries-the-major.md)", module, manifest["."], want)
	}
}

func TestPublishedInstall_everyPageShowsTheDeclaredModule(t *testing.T) {
	want := "go install " + declaredModule(t) + "/cmd/gplay@latest"
	command := regexp.MustCompile(`go install ` + regexp.QuoteMeta(repoModule) + `\S*?@latest`)
	for _, page := range []string{
		"README.md",
		"website/src/components/InstallTabs.astro",
		"website/src/content/docs/docs/getting-started/installation.md",
	} {
		shown := command.FindAllString(string(readRepoFile(t, page)), -1)
		if len(shown) == 0 {
			t.Errorf("%s no longer shows a go install command: update this list", page)
		}
		for _, got := range shown {
			if got != want {
				t.Errorf("%s shows %q, want %q", page, got, want)
			}
		}
	}
}

func TestModulePathFor(t *testing.T) {
	for version, want := range map[string]string{
		"0.18.0": repoModule,
		"1.7.1":  repoModule,
		"2.9.0":  repoModule + "/v2",
		"3.0.0":  repoModule + "/v3",
		"10.1.0": repoModule + "/v10",
	} {
		if got := modulePathFor(version); got != want {
			t.Errorf("modulePathFor(%q) = %q, want %q", version, got, want)
		}
	}
}

func modulePathFor(version string) string {
	major, _, _ := strings.Cut(version, ".")
	if major == "0" || major == "1" {
		return repoModule
	}
	return repoModule + "/v" + major
}

func declaredModule(t *testing.T) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^module (\S+)$`).FindSubmatch(readRepoFile(t, "go.mod"))
	if m == nil {
		t.Fatal("go.mod has no module line")
	}
	return string(m[1])
}

func readRepoFile(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
