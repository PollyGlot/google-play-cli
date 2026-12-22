package destfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/destfile"
)

func writeThenFail(cause error) func(io.Writer) (int64, error) {
	return func(w io.Writer) (int64, error) {
		n, err := w.Write([]byte("PK\x03\x04half"))
		if err != nil {
			return int64(n), err
		}
		return int64(n), cause
	}
}

func payload(s string) func(io.Writer) (int64, error) {
	return func(w io.Writer) (int64, error) {
		n, err := io.WriteString(w, s)
		return int64(n), err
	}
}

func assertExit20(t *testing.T, err error) {
	t.Helper()
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() != 20 {
		t.Fatalf("err = %v, want exit 20", err)
	}
}

func TestStream_emptyBody_createsEmptyFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.apk")
	if _, err := destfile.Stream(dest, func(io.Writer) (int64, error) { return 0, nil }); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if fi, err := os.Stat(dest); err != nil || fi.Size() != 0 {
		t.Errorf("dest = %v (err %v), want an empty file", fi, err)
	}
}

func TestStream_unopenableDest_exit20_beforeFetch(t *testing.T) {
	cases := map[string]string{
		"missing parent": filepath.Join(t.TempDir(), "missing-dir", "out.apk"),
		"directory":      t.TempDir(),
	}
	for name, dest := range cases {
		t.Run(name, func(t *testing.T) {
			fetched := false
			_, err := destfile.Stream(dest, func(io.Writer) (int64, error) {
				fetched = true
				return 0, errors.New("404")
			})
			assertExit20(t, err)
			if fetched {
				t.Error("an unopenable dest must fail before the fetch")
			}
		})
	}
	if fi, err := os.Stat(cases["directory"]); err != nil || !fi.IsDir() {
		t.Errorf("a dest that could not be opened must be left alone (err %v)", err)
	}
}

func TestStream_failure_leavesExistingFileIntact(t *testing.T) {
	const previous = "previous-apk-bytes"
	dest := filepath.Join(t.TempDir(), "out.apk")
	if err := os.WriteFile(dest, []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
	want := errors.New("connection reset")
	if _, err := destfile.Stream(dest, writeThenFail(want)); !errors.Is(err, want) {
		t.Fatalf("err = %v, want the fetch error", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != previous {
		t.Errorf("dest = %q (err %v), want it intact as %q", got, err, previous)
	}
}

func TestStream_failure_removesFileItCreated(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.apk")
	if _, err := destfile.Stream(dest, writeThenFail(errors.New("cut"))); err == nil {
		t.Fatal("expected the failure")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("a file the stream created must be removed on failure (stat err %v)", err)
	}
}

func TestStream_success_rewritesExistingFileInPlace(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.apk")
	if err := os.WriteFile(dest, []byte("a much longer previous payload than the new one"), 0o640); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	n, err := destfile.Stream(dest, payload("new"))
	if err != nil || n != 3 {
		t.Fatalf("Stream = %d, %v; want 3, nil", n, err)
	}
	after, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || after.Mode() != before.Mode() {
		t.Errorf("dest must keep its inode and mode: before %v, after %v", before.Mode(), after.Mode())
	}
	if got, _ := os.ReadFile(dest); string(got) != "new" {
		t.Errorf("dest = %q, want %q", got, "new")
	}
}
