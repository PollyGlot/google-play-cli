//go:build unix

package destfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/destfile"
)

func TestStream_noStagingFolder_exit20_beforeFetch_destIntact(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only folder")
	}
	const previous = "previous-apk-bytes"
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.apk")
	if err := os.WriteFile(dest, []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	fetched := false
	_, err := destfile.Stream(dest, func(io.Writer) (int64, error) {
		fetched = true
		return 0, errors.New("404")
	})
	assertExit20(t, err)
	if fetched {
		t.Error("a download that cannot be staged must fail before the fetch")
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != previous {
		t.Errorf("dest = %q (err %v), want it intact as %q", got, err, previous)
	}
}

func TestStream_stagesNextToDest_evenWithoutTMPDIR(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.apk")
	if err := os.WriteFile(dest, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if _, err := destfile.Stream(dest, payload("new")); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if got, _ := os.ReadFile(dest); string(got) != "new" {
		t.Errorf("dest = %q, want %q", got, "new")
	}
	assertOnlyEntry(t, dir, "out.apk")
}

func TestStream_failure_leavesNoStagingFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.apk")
	if err := os.WriteFile(dest, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := destfile.Stream(dest, writeThenFail(errors.New("cut"))); err == nil {
		t.Fatal("expected the failure")
	}
	assertOnlyEntry(t, dir, "out.apk")
}

func TestStream_danglingSymlink_failureRemovesCreatedTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.apk")
	link := filepath.Join(dir, "out.apk")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := destfile.Stream(link, writeThenFail(errors.New("cut"))); err == nil {
		t.Fatal("expected the failure")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("the target the stream created must be removed on failure (lstat err %v)", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the symlink itself must be left alone (err %v)", err)
	}
}

func assertOnlyEntry(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder holds %v, want only %s", names, name)
	}
}

func TestStream_relativeSymlinkChain_successWritesFinalTarget(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub/hop", filepath.Join(dir, "out.apk")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.apk", filepath.Join(dir, "sub", "hop")); err != nil {
		t.Fatal(err)
	}
	if _, err := destfile.Stream(filepath.Join(dir, "out.apk"), payload("new")); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "sub", "target.apk")); err != nil || string(got) != "new" {
		t.Errorf("target = %q (err %v), want %q", got, err, "new")
	}
}

func TestStream_dotDotLinkUnderSymlinkedFolder_resolvesLikeTheKernel(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"front", filepath.Join("actual", "sub")} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "actual", "sub"), filepath.Join(dir, "front", "dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "target.apk"), filepath.Join(dir, "actual", "sub", "out.apk")); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "front", "dir", "out.apk")
	if _, err := destfile.Stream(dest, payload("new")); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "new" {
		t.Errorf("dest reads %q (err %v), want %q through the link", got, err, "new")
	}
	if _, err := os.Lstat(filepath.Join(dir, "front", "target.apk")); !os.IsNotExist(err) {
		t.Errorf("a lexically cleaned target was created (lstat err %v)", err)
	}
}
