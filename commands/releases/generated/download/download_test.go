package download_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"golang.org/x/oauth2"

	downloadcmd "github.com/PollyGlot/google-play-cli/v2/commands/releases/generated/download"
	"github.com/PollyGlot/google-play-cli/v2/internal/apihint"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const apkBytes = "PK\x03\x04generated-apk-payload"

type dlRT struct {
	mu     sync.Mutex
	calls  []string
	getURL string
	status int
}

func (r *dlRT) serve(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if resp, ok := testkit.TokenResponse(req); ok {
		r.calls = append(r.calls, "POST /token")
		return resp, nil
	}
	r.calls = append(r.calls, req.Method+" "+req.URL.Path)
	r.getURL = req.URL.String()
	if r.status != 0 {
		return testkit.Response(r.status, `{"error":{"message":"nope"}}`), nil
	}
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"application/octet-stream"}},
		Body:       io.NopCloser(strings.NewReader(apkBytes)),
	}, nil
}

func signedSAJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, _ := json.Marshal(map[string]any{"type": "service_account", "project_id": "p", "private_key": string(pemBytes), "client_email": "ci@p.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token"})
	return raw
}

func newRC(t *testing.T, rt http.RoundTripper) (*kernel.RunContext, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(signedSAJSON(t))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	var stdout, stderr bytes.Buffer
	rc := kernel.NewForTest(ctx, kernel.Boot{Stdout: &stdout, Stderr: &stderr}, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc, &stdout, &stderr
}

func TestRun_writesBytesToFile(t *testing.T) {
	rt := &dlRT{}
	rc, stdout, stderr := newRC(t, testkit.RoundTripFunc(rt.serve))
	dest := filepath.Join(t.TempDir(), "out.apk")

	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "dl-abc", Dest: dest})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got, rerr := os.ReadFile(dest)
	if rerr != nil {
		t.Fatalf("ReadFile: %v", rerr)
	}
	if string(got) != apkBytes {
		t.Errorf("file = %q, want %q", got, apkBytes)
	}
	if !strings.Contains(rt.getURL, "/generatedApks/142/downloads/dl-abc:download") || !strings.Contains(rt.getURL, "alt=media") {
		t.Errorf("url %q missing :download / alt=media", rt.getURL)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout should stay empty for a file download, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "✓") || !strings.Contains(stderr.String(), dest) {
		t.Errorf("stderr %q should carry the ✓ confirmation naming the dest", stderr.String())
	}
}

func TestRun_destDash_streamsToStdout(t *testing.T) {
	rt := &dlRT{}
	rc, stdout, stderr := newRC(t, testkit.RoundTripFunc(rt.serve))

	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "dl-abc", Dest: "-"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stdout.String() != apkBytes {
		t.Errorf("stdout = %q, want raw apk bytes", stdout.String())
	}
	if !strings.Contains(stderr.String(), "✓") || !strings.Contains(stderr.String(), "stdout") {
		t.Errorf("stderr %q should confirm the stdout stream", stderr.String())
	}
}

func TestRun_404_exit30_noPartialFile(t *testing.T) {
	rt := &dlRT{status: 404}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
	dest := filepath.Join(t.TempDir(), "out.apk")

	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "bad", Dest: dest})
	assertExit(t, err, 30)
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Errorf("a failed download must not leave a partial file at %s", dest)
	}
}

func TestRun_failedDownload_leavesExistingDestIntact(t *testing.T) {
	const previous = "previous-apk-bytes"
	cases := []struct {
		name string
		rt   http.RoundTripper
	}{
		{"404", testkit.RoundTripFunc((&dlRT{status: 404}).serve)},
		{"transport error", testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			if resp, ok := testkit.TokenResponse(req); ok {
				return resp, nil
			}
			return nil, errors.New("connection reset")
		})},
		{"200 cut mid-body", testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			if resp, ok := testkit.TokenResponse(req); ok {
				return resp, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(io.MultiReader(strings.NewReader("PK\x03\x04half"), iotest.ErrReader(errors.New("connection reset")))),
			}, nil
		})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rc, _, _ := newRC(t, c.rt)
			dir := t.TempDir()
			dest := filepath.Join(dir, "out.apk")
			if err := os.WriteFile(dest, []byte(previous), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "bad", Dest: dest})
			if err == nil {
				t.Fatal("expected the download to fail")
			}
			got, rerr := os.ReadFile(dest)
			if rerr != nil || string(got) != previous {
				t.Errorf("existing dest = %q (err %v), want it intact as %q", got, rerr, previous)
			}
		})
	}
}

func TestRun_success_replacesExistingDest(t *testing.T) {
	rt := &dlRT{}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.apk")
	if err := os.WriteFile(dest, []byte("a much longer previous payload than the new one"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "dl-abc", Dest: dest}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != apkBytes {
		t.Errorf("dest = %q (err %v), want %q", got, err, apkBytes)
	}
}

func TestRun_bodyCutMidStream_leavesNoPartialFile(t *testing.T) {
	rc, _, _ := newRC(t, testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if resp, ok := testkit.TokenResponse(req); ok {
			return resp, nil
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(io.MultiReader(strings.NewReader("PK\x03\x04half"), iotest.ErrReader(errors.New("connection reset")))),
		}, nil
	}))
	dest := filepath.Join(t.TempDir(), "out.apk")

	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "dl-abc", Dest: dest})
	if err == nil {
		t.Fatal("expected the cut download to fail")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Errorf("a download cut mid-body must not leave a partial file at %s", dest)
	}
}

func TestRun_destParentMissing_exit20_noRequest(t *testing.T) {
	rt := &dlRT{status: 404}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
	dest := filepath.Join(t.TempDir(), "missing-dir", "out.apk")

	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "bad", Dest: dest})
	assertExit(t, err, 20)
	if len(rt.calls) != 0 {
		t.Errorf("an unopenable --dest must fail before any request; calls=%v", rt.calls)
	}
}

func TestRun_symlinkDest_writesThroughToTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	rt := &dlRT{}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
	dir := t.TempDir()
	target := filepath.Join(dir, "target.apk")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	link := filepath.Join(dir, "link.apk")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	if err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "dl-abc", Dest: link}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("dest %s must stay a symlink (err %v)", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != apkBytes {
		t.Errorf("symlink target = %q (err %v), want the downloaded bytes", got, err)
	}
}

func TestRun_403_exit11(t *testing.T) {
	rt := &dlRT{status: 403}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
	err := downloadcmd.Run(rc, downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "x", Dest: "-"})
	assertExit(t, err, 11)
	var fe *apihint.ForbiddenError
	if !errors.As(err, &fe) {
		t.Errorf("error = %T %v, want the canonical *apihint.ForbiddenError hint", err, err)
	}
}

func TestRun_validation_exit2_noNetwork(t *testing.T) {
	cases := []struct {
		name string
		in   downloadcmd.Input
	}{
		{"missing downloadId", downloadcmd.Input{Package: "com.example.app", VersionCode: 142, Dest: "-"}},
		{"missing version", downloadcmd.Input{Package: "com.example.app", DownloadID: "x", Dest: "-"}},
		{"missing dest", downloadcmd.Input{Package: "com.example.app", VersionCode: 142, DownloadID: "x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rt := &dlRT{}
			rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve))
			err := downloadcmd.Run(rc, c.in)
			assertExit(t, err, 2)
			if len(rt.calls) != 0 {
				t.Errorf("must not reach the network; calls=%v", rt.calls)
			}
		})
	}
}

func assertExit(t *testing.T, err error, want int) {
	t.Helper()
	var c interface{ ExitCode() int }
	if !errors.As(err, &c) || c.ExitCode() != want {
		t.Fatalf("err = %v, want exit %d", err, want)
	}
}
