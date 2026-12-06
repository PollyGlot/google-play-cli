//go:build unix

package destfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/PollyGlot/google-play-cli/internal/destfile"
)

func TestStream_fifoDest_readerSeesEOFOnFailure_fifoKept(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(dest, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	read := make(chan error, 1)
	go func() {
		r, err := os.Open(dest)
		if err == nil {
			_, err = io.Copy(io.Discard, r)
			_ = r.Close()
		}
		read <- err
	}()
	t.Cleanup(func() {
		if w, err := os.OpenFile(dest, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = w.Close()
		}
	})

	want := errors.New("404")
	if _, err := destfile.Stream(dest, func(io.Writer) (int64, error) { return 0, want }); !errors.Is(err, want) {
		t.Fatalf("err = %v, want the fetch error", err)
	}
	select {
	case err := <-read:
		if err != nil {
			t.Errorf("reader: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the FIFO reader is still blocked: the dest was never opened")
	}
	if fi, err := os.Lstat(dest); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("a FIFO dest must never be removed (err %v)", err)
	}
}
