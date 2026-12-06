package download_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/oauth2"

	downloadcmd "github.com/PollyGlot/google-play-cli/commands/releases/system-apks/download"
	"github.com/PollyGlot/google-play-cli/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/internal/kernel"
	"github.com/PollyGlot/google-play-cli/internal/output"
	"github.com/PollyGlot/google-play-cli/internal/testkit"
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
