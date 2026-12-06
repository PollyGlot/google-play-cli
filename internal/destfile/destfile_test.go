package destfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/destfile"
)

func TestStream_emptyBody_createsEmptyFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.apk")
	if _, err := destfile.Stream(dest, func(io.Writer) (int64, error) { return 0, nil }); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if fi, err := os.Stat(dest); err != nil || fi.Size() != 0 {
		t.Errorf("dest = %v (err %v), want an empty file", fi, err)
	}
}

func TestStream_failureBeforeFirstByte_neverOpensDest(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "missing-dir", "out.apk")
	want := errors.New("404")
	_, err := destfile.Stream(dest, func(io.Writer) (int64, error) { return 0, want })
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want the fetch error untouched, not an open error", err)
	}
}

func TestStream_unopenableDest_exit20(t *testing.T) {
	dest := t.TempDir()
	_, err := destfile.Stream(dest, func(w io.Writer) (int64, error) {
		n, err := w.Write([]byte("PK"))
		return int64(n), err
	})
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() != 20 {
		t.Fatalf("err = %v, want exit 20", err)
	}
	if fi, statErr := os.Stat(dest); statErr != nil || !fi.IsDir() {
		t.Errorf("a dest that could not be opened must be left alone (err %v)", statErr)
	}
}
