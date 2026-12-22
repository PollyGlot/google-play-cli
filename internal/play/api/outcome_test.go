package api_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"

	"github.com/PollyGlot/google-play-cli/v2/internal/apiregistry"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/apks"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/appstore"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/bundles"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/customapps"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/expansionfiles"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/mappings"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/sharing"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
	"github.com/PollyGlot/google-play-cli/v2/internal/transport"
)

const writeOutcomeUnknown exit.Code = "WRITE_OUTCOME_UNKNOWN"

type failure struct {
	name     string
	reply    func(*http.Request) (*http.Response, error)
	exitCode int
	landed   bool
	plain    exit.Code
}

func replies(status int) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) {
		return testkit.Response(status, `{"error":{"message":"backend error"}}`), nil
	}
}

func breaks(err error) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) { return nil, err }
}

func cutsTheBody(*http.Request) (*http.Response, error) {
	resp := testkit.Response(200, "")
	resp.Body = io.NopCloser(io.MultiReader(strings.NewReader(`{"id":`), iotest.ErrReader(syscall.ECONNRESET)))
	return resp, nil
}

var failures = []failure{
	{"500", replies(500), 40, true, exit.CodeUpstreamUnavailable},
	{"503", replies(503), 40, true, exit.CodeUpstreamUnavailable},
	{"reset after sending", breaks(&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}), 50, true, exit.CodeNetworkError},
	{"timeout after sending", breaks(context.DeadlineExceeded), 50, true, exit.CodeNetworkError},
	{"success cut mid-body", cutsTheBody, 50, true, exit.CodeNetworkError},
	{"429", replies(429), 60, false, exit.CodeRateLimitExceeded},
	{"connection refused", breaks(&net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}), 50, false, exit.CodeNetworkError},
	{"DNS failure", breaks(&net.DNSError{Err: "no such host", Name: "androidpublisher.googleapis.com"}), 50, false, exit.CodeNetworkError},
}

func client(serve func(*http.Request) (*http.Response, error), sent *int) *http.Client {
	return &http.Client{Transport: testkit.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		*sent++
		return serve(req)
	})}
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

func callFor(m apiregistry.Method) api.Call {
	c := api.Call{Method: m, Params: map[string]string{}, Target: pkg, Media: m.UploadTemplate != ""}
	for _, p := range pathParam.FindAllStringSubmatch(m.URLTemplate, -1) {
		c.Params[p[1]] = "x"
	}
	return c
}

func registeredMethods(t *testing.T) []apiregistry.Method {
	t.Helper()
	var out []apiregistry.Method
	for _, e := range apiregistry.Entries() {
		m, err := apiregistry.Resolve(e.MethodID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func TestEveryRegisteredMethod_failureClassification(t *testing.T) {
	writes := 0
	for _, m := range registeredMethods(t) {
		if !m.Idempotent {
			writes++
		}
		for _, f := range failures {
			sent := 0
			_, err := api.Do(context.Background(), client(f.reply, &sent), callFor(m))
			if sent != 1 {
				t.Fatalf("%s, %s: %d request(s) sent, want 1 (err = %v)", m.ID, f.name, sent, err)
			}
			want := f.plain
			if f.landed && !m.Idempotent {
				want = writeOutcomeUnknown
			}
			d := exit.Classify(err)
			if d.Code != want || d.Retryable != (want == f.plain) || d.ExitCode != f.exitCode {
				t.Errorf("%s, %s: %s retryable=%v exit=%d, want %s retryable=%v exit=%d",
					m.ID, f.name, d.Code, d.Retryable, d.ExitCode, want, want == f.plain, f.exitCode)
			}
		}
	}
	if writes < 40 {
		t.Fatalf("walked %d non-idempotent methods: the registry no longer marks them", writes)
	}
}

func TestEveryRegisteredMethod_retryableMatchesWhatRetryReplays(t *testing.T) {
	for _, m := range registeredMethods(t) {
		if m.ID == "androidpublisher.edits.commit" {
			continue
		}
		for _, f := range failures {
			if f.name == "success cut mid-body" {
				continue
			}
			sent := 0
			c := client(f.reply, &sent)
			c.Transport = transport.WithRetry(c.Transport, transport.RetryOptions{MaxRetries: 1, BaseDelay: 1, MaxDelay: 1})
			_, err := api.Do(context.Background(), c, callFor(m))
			if d := exit.Classify(err); d.Retryable != (sent == 2) {
				t.Errorf("%s, %s: retryable=%v but --retry sent it %d time(s)", m.ID, f.name, d.Retryable, sent)
			}
		}
	}
}

type mediaWrite func(ctx context.Context, hc *http.Client, path string) error

var mediaWrites = map[string]mediaWrite{
	"androidpublisher.edits.apks.upload": func(ctx context.Context, hc *http.Client, path string) error {
		_, err := apks.Upload(ctx, hc, pkg, "e1", path)
		return err
	},
	"androidpublisher.edits.bundles.upload": func(ctx context.Context, hc *http.Client, path string) error {
		_, err := bundles.Upload(ctx, hc, pkg, "e1", path)
		return err
	},
	"androidpublisher.edits.deobfuscationfiles.upload": func(ctx context.Context, hc *http.Client, path string) error {
		_, err := mappings.Upload(ctx, hc, pkg, "e1", 7, "proguard", path)
		return err
	},
	"androidpublisher.edits.expansionfiles.upload": func(ctx context.Context, hc *http.Client, path string) error {
		_, err := expansionfiles.Upload(ctx, hc, pkg, "e1", 7, "main", path)
		return err
	},
	"androidpublisher.edits.images.upload": func(ctx context.Context, hc *http.Client, _ string) error {
		_, err := images.Upload(ctx, hc, pkg, "e1", "en-US", "icon", []byte("png"), "")
		return err
	},
	"androidpublisher.internalappsharingartifacts.uploadapk": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := sharing.UploadAPK(ctx, hc, pkg, path)
		return err
	},
	"androidpublisher.internalappsharingartifacts.uploadbundle": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := sharing.UploadBundle(ctx, hc, pkg, path)
		return err
	},
	"androidpublisher.appstoreappsreview.uploadapk": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := appstore.UploadAPK(ctx, hc, "com.example.store", pkg, path)
		return err
	},
	"androidpublisher.appstoreappsreview.uploadimage": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := appstore.UploadImage(ctx, hc, "com.example.store", pkg, path)
		return err
	},
	"androidpublisher.appstoreappsreview.uploadappstoreapppolicydeclarationfile": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := appstore.UploadPolicyDeclarationFile(ctx, hc, "com.example.store", pkg, path)
		return err
	},
	"playcustomapp.accounts.customApps.create": func(ctx context.Context, hc *http.Client, path string) error {
		_, _, err := customapps.Create(ctx, hc, "123", path, customapps.CreateOpts{Title: "App", LanguageCode: "en-US"})
		return err
	},
}

func TestEveryMediaWrite_failureClassification(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artifact.bin")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 64), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, m := range registeredMethods(t) {
		if m.Idempotent || m.UploadTemplate == "" {
			continue
		}
		send, ok := mediaWrites[m.ID]
		if !ok {
			t.Errorf("%s uploads media but no case here sends it through its module: add one", m.ID)
			continue
		}
		for _, f := range failures {
			if f.name == "success cut mid-body" {
				continue
			}
			resumable := false
			sent := 0
			err := send(context.Background(), client(func(req *http.Request) (*http.Response, error) {
				resumable = req.URL.Query().Get("uploadType") == "resumable"
				return f.reply(req)
			}, &sent), path)
			want := f.plain
			if f.landed && !resumable {
				want = writeOutcomeUnknown
			}
			if d := exit.Classify(err); d.Code != want || d.Retryable != (want == f.plain) || d.ExitCode != f.exitCode {
				t.Errorf("%s, %s on the first request (opens a session = %v): %s retryable=%v exit=%d, want %s exit=%d (err = %v)",
					m.ID, f.name, resumable, d.Code, d.Retryable, d.ExitCode, want, f.exitCode, err)
			}
		}
	}
}

func TestEveryResumableWrite_sessionGoneAfterTheLastByte_isUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artifact.bin")
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 64), 0o600); err != nil {
		t.Fatal(err)
	}
	sessions := 0
	for id, send := range mediaWrites {
		opened := false
		sent := 0
		err := send(context.Background(), client(func(req *http.Request) (*http.Response, error) {
			if req.URL.Query().Get("uploadType") != "resumable" {
				return testkit.Response(404, `{"error":{"code":404,"message":"not found"}}`), nil
			}
			opened = true
			resp := testkit.Response(200, "")
			resp.Header.Set("Location", "https://androidpublisher.googleapis.com/session/1")
			return resp, nil
		}, &sent), path)
		if !opened {
			continue
		}
		sessions++
		if d := exit.Classify(err); d.Code != writeOutcomeUnknown || d.Retryable || d.ExitCode != 60 {
			t.Errorf("%s: %s retryable=%v exit=%d, want %s exit 60 (err = %v)", id, d.Code, d.Retryable, d.ExitCode, writeOutcomeUnknown, err)
		}
	}
	if sessions < 7 {
		t.Errorf("only %d upload methods opened a session", sessions)
	}
}

func TestResumableWrite_sessionFailure(t *testing.T) {
	const twoChunks = api.ResumableChunkSize + 64
	gone := step{status: 404, body: `{"error":{"code":404,"message":"Upload session not found"}}`}
	lost := step{status: 503}
	cases := []struct {
		name string
		size int
		puts []step
		code exit.Code
		exit int
	}{
		{"expired after the answer to the last chunk was lost", 64, []step{lost, gone}, writeOutcomeUnknown, 60},
		{"expired after every byte was acknowledged", 64, []step{{status: 308, rng: "bytes=0-63"}, gone}, writeOutcomeUnknown, 60},
		{"expired on the last chunk", 64, []step{gone}, writeOutcomeUnknown, 60},
		{"expired on the last chunk of two", twoChunks, []step{{status: 308, rng: "bytes=0-8388607"}, lost, gone}, writeOutcomeUnknown, 60},
		{"never confirmed after the last chunk", 64, repeat(9, lost), writeOutcomeUnknown, 40},
		{"throttled after the answer to the last chunk was lost", 64, append([]step{lost}, repeat(8, step{status: 429})...), writeOutcomeUnknown, 60},
		{"expired before the last chunk", twoChunks, []step{lost, gone}, exit.CodeUploadSessionExpired, 60},
		{"expired once the server said bytes were missing", twoChunks, []step{{status: 308, rng: "bytes=0-8388607"}, lost, {status: 308}, gone}, exit.CodeUploadSessionExpired, 60},
		{"5xx before the last chunk", twoChunks, repeat(9, lost), exit.CodeUpstreamUnavailable, 40},
		{"last chunk refused by a rate limit", 64, repeat(9, step{status: 429}), exit.CodeRateLimitExceeded, 60},
		{"every byte acknowledged after a rate limit", 64, append([]step{{status: 429}}, repeat(9, step{status: 308, rng: "bytes=0-63"})...), writeOutcomeUnknown, 30},
		{"last chunk refused", 64, []step{{status: 403}}, exit.CodePermissionDenied, 11},
	}
	create := apiregistry.MustResolve("playcustomapp.accounts.customApps.create")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := run(t, &resumeRT{t: t, putSteps: tc.puts}, tc.size)
			err = api.ForMethod(create, err)
			d := exit.Classify(err)
			retryable := tc.code != writeOutcomeUnknown && tc.code != exit.CodePermissionDenied
			if d.Code != tc.code || d.Retryable != retryable || d.ExitCode != tc.exit {
				t.Errorf("%s retryable=%v exit=%d, want %s retryable=%v exit=%d (err = %v)", d.Code, d.Retryable, d.ExitCode, tc.code, retryable, tc.exit, err)
			}
			if advised := strings.Contains(d.Message, "run the upload again"); advised != (tc.code == exit.CodeUploadSessionExpired) {
				t.Errorf("message %q: tells to run the upload again = %v", d.Message, advised)
			}
			if d := exit.Classify(api.LeftUncommitted(err)); d.Code == writeOutcomeUnknown {
				t.Errorf("staged in an Edit that was never committed: %s, want the failure's own code", d.Code)
			}
		})
	}
}

func TestCustomAppsCreate_sessionExpiredAfterTheLastByte_isUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.aab")
	if err := os.WriteFile(path, []byte("aab"), 0o600); err != nil {
		t.Fatal(err)
	}
	sent := 0
	hc := client(func(req *http.Request) (*http.Response, error) {
		switch {
		case req.Method == http.MethodPost:
			resp := testkit.Response(200, "")
			resp.Header.Set("Location", "https://playcustomapp.googleapis.com/session/1")
			return resp, nil
		case req.ContentLength > 0:
			return nil, &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}
		}
		return testkit.Response(404, `{"error":{"code":404,"message":"Upload session not found"}}`), nil
	}, &sent)
	_, _, err := customapps.Create(context.Background(), hc, "123", path, customapps.CreateOpts{Title: "App", LanguageCode: "en-US"})
	if d := exit.Classify(err); d.Code != writeOutcomeUnknown || d.Retryable || d.ExitCode != 60 {
		t.Errorf("%s retryable=%v exit=%d after %d requests, want %s exit 60: the app may exist (err = %v)", d.Code, d.Retryable, d.ExitCode, sent, writeOutcomeUnknown, err)
	}
}

func TestWrite_failureBeforeItIsSent_keepsItsOwnCode(t *testing.T) {
	refused := &token.AuthError{StatusCode: 400, Body: "invalid_grant"}
	sent := 0
	_, err := api.Do(context.Background(), client(breaks(refused), &sent), callFor(mRefund))
	if d := exit.Classify(err); d.Code != exit.CodeAuthFailed || d.ExitCode != 10 {
		t.Errorf("refused token: %s exit=%d, want AUTH_FAILED exit 10", d.Code, d.ExitCode)
	}
	_, err = api.Do(context.Background(), client(replies(200), &sent), api.Call{Method: mRefund, Target: pkg})
	if d := exit.Classify(err); d.Code != exit.CodeGenericError || d.ExitCode != 1 {
		t.Errorf("unbuildable request: %s exit=%d, want GENERIC_ERROR exit 1", d.Code, d.ExitCode)
	}
	if !strings.Contains(err.Error(), "missing value for path parameter") {
		t.Errorf("err = %v, want the build failure", err)
	}
}
