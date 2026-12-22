package tree

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/listing"
	"github.com/PollyGlot/google-play-cli/v2/internal/pathguard"
)

func sharedTranslations(t *testing.T) string {
	t.Helper()
	shared := t.TempDir()
	target := filepath.Join(shared, "title.txt")
	if err := os.WriteFile(target, []byte("Shared title\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	localeDir := filepath.Join(dir, "en-US")
	if err := os.MkdirAll(localeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(localeDir, "title.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return dir
}

func TestReadRefusesSharedLocaleAndNamesTheHatch(t *testing.T) {
	dir := sharedTranslations(t)

	_, err := Read(dir)
	if err == nil {
		t.Fatal("Read followed a field file symlinked out of the tree with the hatch unset")
	}
	if !strings.Contains(err.Error(), pathguard.EnvAllowExternalSymlinks) {
		t.Errorf("the refusal does not name %s: %v", pathguard.EnvAllowExternalSymlinks, err)
	}
}

func TestReadFollowsSharedLocaleUnderTheHatch(t *testing.T) {
	dir := sharedTranslations(t)
	var notes bytes.Buffer
	t.Cleanup(pathguard.SetNoteWriter(&notes))
	t.Setenv(pathguard.EnvAllowExternalSymlinks, "1")

	tr, err := Read(dir)
	if err != nil {
		t.Fatalf("the hatch did not lift the refusal: %v", err)
	}
	l, ok := tr["en-US"]
	if !ok {
		t.Fatalf("the shared locale is missing from the tree: %+v", tr)
	}
	if v, _ := l.Get(listing.Title); v != "Shared title" {
		t.Errorf("title = %q, want the shared file's contents", v)
	}
	if !strings.Contains(notes.String(), "NOTE: ") {
		t.Errorf("nothing was reported on stderr for a path that left the tree: %q", notes.String())
	}
}

func TestWriteStaysContainedUnderTheHatch(t *testing.T) {
	dir := t.TempDir()
	var notes bytes.Buffer
	t.Cleanup(pathguard.SetNoteWriter(&notes))
	t.Setenv(pathguard.EnvAllowExternalSymlinks, "1")

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "en-US")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	tr := listing.Tree{"en-US": listingWithTitle(t, "en-US", "From the store")}

	if err := Write(dir, tr); err == nil {
		t.Fatal("Write followed a symlink out of the tree because the hatch was set")
	} else if !strings.Contains(err.Error(), pathguard.EnvAllowExternalSymlinks) {
		t.Errorf("the refusal does not explain that the hatch does not cover an API-derived path: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "title.txt")); err == nil {
		t.Error("store content was written outside the tree")
	}
	if notes.Len() != 0 {
		t.Errorf("a refusal must not emit a NOTE, got %q", notes.String())
	}
}

func TestWriteRefusesTraversingAPILocaleUnderTheHatch(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(pathguard.SetNoteWriter(&bytes.Buffer{}))
	t.Setenv(pathguard.EnvAllowExternalSymlinks, "1")

	tr := listing.Tree{"../escaped": listingWithTitle(t, "../escaped", "From the store")}

	if err := Write(dir, tr); err == nil {
		t.Fatal("a traversing API locale was accepted because the hatch was set")
	}
}
