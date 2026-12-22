package reply

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

type replyRT struct {
	t      *testing.T
	status map[string]int

	mu        sync.Mutex
	posted    []string
	tokenHits int
}

func (r *replyRT) serve(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resp, ok := testkit.TokenResponse(req); ok {
		r.tokenHits++
		return resp, nil
	}
	if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, ":reply") {
		r.t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
		return nil, nil
	}
	id := reviewIDFromPath(req.URL.Path)
	r.posted = append(r.posted, id)
	code := 200
	if c, ok := r.status[id]; ok {
		code = c
	}
	if code != 200 {
		return testkit.Response(code, fmt.Sprintf(`{"error":{"code":%d,"message":"nope"}}`, code)), nil
	}
	return testkit.Response(http.StatusOK, fmt.Sprintf(`{"result":{"replyText":"echo for %s"}}`, id)), nil
}

func reviewIDFromPath(p string) string {
	const marker = "/reviews/"
	i := strings.Index(p, marker)
	if i < 0 {
		return ""
	}
	seg := strings.TrimSuffix(p[i+len(marker):], ":reply")
	if dec, err := url.PathUnescape(seg); err == nil {
		return dec
	}
	return seg
}

func signedSAJSON(t *testing.T) []byte {
	t.Helper()
	key := testkit.RSAKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	raw, err := json.Marshal(map[string]any{
		"type":         "service_account",
		"project_id":   "test-proj",
		"private_key":  string(pemBytes),
		"client_email": "playci@test-proj.iam.gserviceaccount.com",
		"token_uri":    "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func newRC(t *testing.T, rt http.RoundTripper, format output.Format, stdin io.Reader) (*kernel.RunContext, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(signedSAJSON(t))
	if err != nil {
		t.Fatalf("serviceaccount.Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	var stdout, stderr bytes.Buffer
	boot := kernel.Boot{Stdout: &stdout, Stderr: &stderr, Stdin: stdin}
	rc := kernel.NewForTest(ctx, boot, kernel.Inputs{Format: format})
	rc.Account = sa
	return rc, &stdout, &stderr
}

func writeTSV(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "replies.tsv")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write tsv: %v", err)
	}
	return p
}

func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var coder interface{ ExitCode() int }
	if !errors.As(err, &coder) {
		t.Fatalf("err = %v (%T), want one implementing ExitCode()", err, err)
	}
	return coder.ExitCode()
}

func TestRun_single_postsAndEchoesJSON(t *testing.T) {
	rt := &replyRT{t: t}
	rc, stdout, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1", Reply: "thanks!"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rt.posted) != 1 || rt.posted[0] != "r1" {
		t.Fatalf("posted = %v, want [r1]", rt.posted)
	}
	if !strings.Contains(stderr.String(), "Reply posted on r1") {
		t.Errorf("stderr should confirm the post; got %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "echo for r1") {
		t.Errorf("stdout should carry the API response; got %q", stdout.String())
	}
}

func TestRun_single_nonJSON_stdoutEmpty(t *testing.T) {
	rt := &replyRT{t: t}
	rc, stdout, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	if err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1", Reply: "hi"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("non-json single mode should leave stdout empty; got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Reply posted on r1") {
		t.Errorf("confirmation should still be on stderr; got %q", stderr.String())
	}
}

func TestRun_reviewIDAndBatch_exit2(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1", Reply: "hi", BatchSet: true, Batch: "f.tsv"})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("review-id + batch: exit = %d, want 2", code)
	}
	if rt.tokenHits != 0 || len(rt.posted) != 0 {
		t.Errorf("mutually-exclusive misuse must not reach the network; posted=%v", rt.posted)
	}
}

func TestRun_noMode_exit2(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app"})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("no mode: exit = %d, want 2", code)
	}
}

func TestRun_reviewIDWithoutReply_exit2(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1"})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("--review-id without --reply: exit = %d, want 2", code)
	}
}

func TestRun_single_forbidden_exit11_withHint(t *testing.T) {
	rt := &replyRT{t: t, status: map[string]int{"r1": 403}}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1", Reply: "hi"})
	if code := exitCodeOf(t, err); code != 11 {
		t.Fatalf("403 should map to exit 11, got %d (err: %v)", code, err)
	}
	if !strings.Contains(err.Error(), "Reply to reviews") {
		t.Errorf("403 should carry the shared 'Reply to reviews' hint; got %q", err.Error())
	}
}

func TestRun_single_unknownReview_exit30(t *testing.T) {
	rt := &replyRT{t: t, status: map[string]int{"bad": 404}}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	err := Run(rc, Input{Package: "com.example.app", ReviewID: "bad", Reply: "hi"})
	if code := exitCodeOf(t, err); code != 30 {
		t.Fatalf("404 should map to exit 30, got %d (err: %v)", code, err)
	}
	if !strings.Contains(err.Error(), "review") || strings.Contains(err.Error(), "gplay apps list") {
		t.Errorf("reply 404 hint should name the review; got %q", err.Error())
	}
}

func TestRun_single_dryRun_noNetwork(t *testing.T) {
	rt := &replyRT{t: t}
	rc, stdout, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	if err := Run(rc, Input{Package: "com.example.app", ReviewID: "r1", Reply: "hi", DryRun: true}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rt.tokenHits != 0 || len(rt.posted) != 0 {
		t.Errorf("--dry-run must not touch the network; posted=%v tokenHits=%d", rt.posted, rt.tokenHits)
	}
	if !strings.Contains(stderr.String(), "DRY-RUN") || !strings.Contains(stderr.String(), "r1") {
		t.Errorf("--dry-run should preview the planned reply on stderr; got %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("--dry-run stdout should be empty; got %q", stdout.String())
	}
}

func TestRun_batch_file_postsEachInOrder(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	path := writeTSV(t, "r1\tthanks\nr2\tcheers\n")
	if err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path}); err != nil {
		t.Fatalf("all-success batch should exit 0; got %v", err)
	}
	if got := rt.posted; len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Fatalf("posted = %v, want [r1 r2] in order", got)
	}
	for _, id := range []string{"r1", "r2"} {
		if !strings.Contains(stderr.String(), "OK "+id) {
			t.Errorf("stderr should report OK %s; got %q", id, stderr.String())
		}
	}
}

func TestRun_batch_stdin(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, strings.NewReader("r1\thi\n"))

	if err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: "-"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rt.posted) != 1 || rt.posted[0] != "r1" {
		t.Fatalf("posted = %v, want [r1] from stdin", rt.posted)
	}
	if !strings.Contains(stderr.String(), "OK r1") {
		t.Errorf("stderr should report OK r1; got %q", stderr.String())
	}
}

func TestRun_batch_perLineFailureContinues_aggregateExit30(t *testing.T) {
	rt := &replyRT{t: t, status: map[string]int{"r2": 404}}
	rc, _, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	path := writeTSV(t, "r1\ta\nr2\tb\nr3\tc\n")
	err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path})

	if got := rt.posted; len(got) != 3 {
		t.Fatalf("all 3 rows must be attempted despite the failure; posted=%v", got)
	}
	if code := exitCodeOf(t, err); code != 30 {
		t.Errorf("aggregate exit = %d, want 30 (highest code seen)", code)
	}
	out := stderr.String()
	if !strings.Contains(out, "OK r1") || !strings.Contains(out, "OK r3") {
		t.Errorf("successful rows should report OK; got %q", out)
	}
	if !strings.Contains(out, "ERR r2") {
		t.Errorf("failed row should report ERR r2; got %q", out)
	}
}

func TestRun_batch_jsonEnvelope(t *testing.T) {
	rt := &replyRT{t: t, status: map[string]int{"r2": 404}}
	rc, stdout, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	path := writeTSV(t, "r1\ta\nr2\tb\n")
	_ = Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path})

	var env struct {
		Results []struct {
			ReviewID string `json:"reviewId"`
			Status   string `json:"status"`
			Error    string `json:"error"`
		} `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("stdout is not the {\"results\":[...]} envelope: %v\n%s", err, stdout.String())
	}
	if len(env.Results) != 2 {
		t.Fatalf("envelope should carry 2 rows, got %d", len(env.Results))
	}
	if env.Results[0].ReviewID != "r1" || env.Results[0].Status != "ok" {
		t.Errorf("row 0 = %+v, want r1/ok", env.Results[0])
	}
	if env.Results[1].ReviewID != "r2" || env.Results[1].Status != "error" || env.Results[1].Error == "" {
		t.Errorf("row 1 = %+v, want r2/error with a message", env.Results[1])
	}
}

func TestRun_batch_malformedLine_reportedAndContinues(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	path := writeTSV(t, "r1\ta\nbroken-no-tab\nr3\tc\n")
	err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path})

	if got := rt.posted; len(got) != 2 || got[0] != "r1" || got[1] != "r3" {
		t.Fatalf("valid rows should still post around a malformed line; posted=%v", got)
	}
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("a malformed line should push the aggregate exit to 2; got %d", code)
	}
	if !strings.Contains(stderr.String(), "ERR") {
		t.Errorf("malformed line should be reported with ERR; got %q", stderr.String())
	}
}

func TestRun_batch_dryRun_noNetwork(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, stderr := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	path := writeTSV(t, "r1\tHe said \"hi\"\nr2\t\"line one\nline two\"\n")
	if err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path, DryRun: true}); err != nil {
		t.Fatalf("dry-run batch should exit 0; got %v", err)
	}
	if rt.tokenHits != 0 || len(rt.posted) != 0 {
		t.Errorf("--dry-run must not touch the network; posted=%v tokenHits=%d", rt.posted, rt.tokenHits)
	}
	want := "DRY-RUN would reply on r1:\n    He said \"hi\"\nDRY-RUN would reply on r2:\n    line one\n    line two\n"
	if stderr.String() != want {
		t.Errorf("dry-run should preview each reply text;\n got %q\nwant %q", stderr.String(), want)
	}
}

func TestRun_overLongReply_warnsAndStillSends(t *testing.T) {
	long := strings.Repeat("é", 351)
	atLimit := strings.Repeat("é", 350)

	run := func(t *testing.T, batch bool, text string) (fake *testkit.Fake, stdout, stderr string) {
		t.Helper()
		fake = testkit.NewFake(testkit.Any(http.StatusOK, `{"result":{"replyText":"echo"}}`)).
			AllowInvalid("ReviewsReplyRequest.replyText")
		rc, out, errb := newRC(t, fake, output.FormatJSON, nil)
		in := Input{Package: "com.example.app", ReviewID: "r1", Reply: text}
		if batch {
			in = Input{Package: "com.example.app", BatchSet: true, Batch: writeTSV(t, "r1\t"+text+"\n")}
		}
		if err := Run(rc, in); err != nil {
			t.Fatalf("Run: %v", err)
		}
		return fake, out.String(), errb.String()
	}

	for _, mode := range []struct {
		name  string
		batch bool
	}{{"single", false}, {"batch", true}} {
		t.Run(mode.name, func(t *testing.T) {
			fake, longOut, longErr := run(t, mode.batch, long)
			_, limitOut, limitErr := run(t, mode.batch, atLimit)

			calls := fake.Calls()
			if len(calls) != 1 {
				t.Fatalf("calls = %d, want the over-long reply sent once", len(calls))
			}
			var body struct {
				ReplyText string `json:"replyText"`
			}
			if err := json.Unmarshal(calls[0].Body, &body); err != nil || body.ReplyText != long {
				t.Errorf("sent body = %s (%v), want the full 351-character reply", calls[0].Body, err)
			}
			want := "warning: reply on r1 is 351 characters, more than the 350 Play documents: Play may reject it\n"
			if !strings.Contains(longErr, want) {
				t.Errorf("stderr = %q, want it to contain %q", longErr, want)
			}
			if strings.Contains(limitErr, "warning:") {
				t.Errorf("a 350-character reply must not warn; stderr = %q", limitErr)
			}
			if longOut != limitOut {
				t.Errorf("stdout changed with the warning:\n got %q\nwant %q", longOut, limitOut)
			}
		})
	}
}

func TestRun_batch_incompleteQuotedReply_postsNothing(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("dryRun=%v", dryRun), func(t *testing.T) {
			rt := &replyRT{t: t}
			rc, stdout, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

			path := writeTSV(t, "r1\tThanks\nr2\t\"Settings\" crash fixed\nr3\tSorry\n")
			err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path, DryRun: dryRun})
			if code := exitCodeOf(t, err); code != 2 {
				t.Errorf("exit = %d, want 2", code)
			}
			if len(rt.posted) != 0 {
				t.Errorf("no reply may post, valid records included; posted=%v", rt.posted)
			}
			if err == nil || !strings.Contains(err.Error(), "line 2:") {
				t.Errorf("error should name line 2; got %v", err)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout must stay empty; got %q", stdout.String())
			}
		})
	}
}

func TestRun_batch_empty_exit2(t *testing.T) {
	rt := &replyRT{t: t}
	rc, _, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatTable, nil)

	path := writeTSV(t, "# only a comment\n\n")
	err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: path})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("empty batch: exit = %d, want 2", code)
	}
}

type failingReader struct {
	err  error
	left int
}

func (r *failingReader) Read([]byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	r.left--
	return 0, r.err
}

func TestRun_batch_readError_usageErrorAndNoStdout(t *testing.T) {
	rt := &replyRT{t: t}
	errRead := errors.New("device unplugged")
	rc, stdout, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, &failingReader{err: errRead, left: 50})

	err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: "-", DryRun: true})
	var ue *exit.UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("a failing --batch reader must end in a usage error; got %v (%T)", err, err)
	}
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout must stay empty when the batch cannot be read; got %q", stdout.String())
	}
}

func TestRun_batch_directory_exit2NamingPath(t *testing.T) {
	rt := &replyRT{t: t}
	rc, stdout, _ := newRC(t, testkit.RoundTripFunc(rt.serve), output.FormatJSON, nil)

	dir := t.TempDir()
	err := Run(rc, Input{Package: "com.example.app", BatchSet: true, Batch: dir, DryRun: true})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("error should name the --batch path %q; got %q", dir, err.Error())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout must stay empty; got %q", stdout.String())
	}
}
