package download_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/oauth2"

	downloadcmd "github.com/PollyGlot/google-play-cli/v2/commands/releases/system-apks/download"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const apkBytes = "PK\x03\x04system-apk-payload"

func newRC(t *testing.T, serve func(*http.Request) (*http.Response, error)) *kernel.RunContext {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rt := testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if resp, ok := testkit.TokenResponse(req); ok {
			return resp, nil
		}
		return serve(req)
	})
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc
}

func body(r io.Reader) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(r)}, nil
	}
}

func run(rc *kernel.RunContext, dest string) error {
	return downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, VariantID: "3", Dest: dest})
}

func TestRun_writesBytesToFile(t *testing.T) {
	rc := newRC(t, body(strings.NewReader(apkBytes)))
	dest := filepath.Join(t.TempDir(), "out.apk")

	if err := run(rc, dest); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != apkBytes {
		t.Errorf("dest = %q (err %v), want %q", got, err, apkBytes)
	}
}

func TestRun_failedDownload_leavesExistingDestIntact(t *testing.T) {
	const previous = "previous-apk-bytes"
	cases := []struct {
		name  string
		serve func(*http.Request) (*http.Response, error)
	}{
		{"404", func(*http.Request) (*http.Response, error) {
			return testkit.Response(404, `{"error":{"message":"nope"}}`), nil
		}},
		{"transport error", func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection reset")
		}},
		{"200 cut mid-body", body(io.MultiReader(strings.NewReader("PK\x03\x04half"), iotest.ErrReader(errors.New("connection reset"))))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rc := newRC(t, c.serve)
			dest := filepath.Join(t.TempDir(), "out.apk")
			if err := os.WriteFile(dest, []byte(previous), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			if err := run(rc, dest); err == nil {
				t.Fatal("expected the download to fail")
			}
			if got, err := os.ReadFile(dest); err != nil || string(got) != previous {
				t.Errorf("existing dest = %q (err %v), want it intact as %q", got, err, previous)
			}
		})
	}
}

func TestRun_bodyCutMidStream_leavesNoPartialFile(t *testing.T) {
	rc := newRC(t, body(io.MultiReader(strings.NewReader("PK\x03\x04half"), iotest.ErrReader(errors.New("connection reset")))))
	dest := filepath.Join(t.TempDir(), "out.apk")

	if err := run(rc, dest); err == nil {
		t.Fatal("expected the cut download to fail")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("a download cut mid-body must not leave a partial file at %s", dest)
	}
}

func TestRun_destParentMissing_exit20_noRequest(t *testing.T) {
	calls := 0
	rc := newRC(t, func(*http.Request) (*http.Response, error) {
		calls++
		return testkit.Response(404, `{"error":{"message":"nope"}}`), nil
	})
	err := run(rc, filepath.Join(t.TempDir(), "missing-dir", "out.apk"))
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() != 20 {
		t.Fatalf("err = %v, want exit 20", err)
	}
	if calls != 0 {
		t.Errorf("an unopenable --dest must fail before any request; calls=%d", calls)
	}
}

func TestRun_symlinkDest_writesThroughToTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	rc := newRC(t, body(strings.NewReader(apkBytes)))
	dir := t.TempDir()
	target := filepath.Join(dir, "target.apk")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	link := filepath.Join(dir, "link.apk")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	if err := run(rc, link); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("dest %s must stay a symlink (err %v)", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != apkBytes {
		t.Errorf("symlink target = %q (err %v), want the downloaded bytes", got, err)
	}
}
