package doctor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/commands/auth/doctor"
	authdoctor "github.com/PollyGlot/google-play-cli/internal/auth/doctor"
	"github.com/PollyGlot/google-play-cli/internal/exit"
	"github.com/PollyGlot/google-play-cli/internal/testkit"
)

type step func(*http.Request) (*http.Response, error)

const never = 10 * time.Minute

func hang(req *http.Request) (*http.Response, error) {
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-time.After(never):
		return nil, errors.New("nothing bounded this request")
	}
}

func stallBody(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(req.Context(), never)
	context.AfterFunc(ctx, cancel)
	resp := testkit.Response(http.StatusOK, "")
	resp.Body = testkit.StalledBody(ctx, []byte(`{"id":`))
	return resp, nil
}

func fail(err error) step {
	return func(*http.Request) (*http.Response, error) { return nil, err }
}

func answer(status int, body string) step {
	return func(*http.Request) (*http.Response, error) { return testkit.Response(status, body), nil }
}

var (
	noSuchHost = &net.DNSError{Err: "no such host", Name: "oauth2.googleapis.com", IsNotFound: true}
	reset      = &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}
	refusal    = answer(http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`)
)

type wire struct {
	token, insert, remove []step
	tokens, inserts       int
	removes               int
}

func (w *wire) serve(req *http.Request) (*http.Response, error) {
	next := func(steps []step, n *int, fallback step) (*http.Response, error) {
		i := *n
		*n++
		if i < len(steps) && steps[i] != nil {
			return steps[i](req)
		}
		return fallback(req)
	}
	switch {
	case testkit.IsTokenRequest(req):
		return next(w.token, &w.tokens, func(r *http.Request) (*http.Response, error) {
			resp, _ := testkit.TokenResponse(r)
			return resp, nil
		})
	case req.Method == http.MethodPost:
		return next(w.insert, &w.inserts, answer(http.StatusOK, `{"id":"e1"}`))
	default:
		return next(w.remove, &w.removes, answer(http.StatusNoContent, ""))
	}
}

func runWired(t *testing.T, ctx context.Context, w *wire, args ...string) ([]authdoctor.CheckResult, error) {
	t.Helper()
	boot := newBoot(t)
	seedActiveAccount(t, boot, signedSAJSON(t))
	var stdout, stderr bytes.Buffer
	cmd := doctor.NewCommand(boot)
	cmd.Flags().Duration("timeout", 0, "")
	cmd.Flags().Int("retry", 0, "")
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(append([]string{"--output", "json", "--package", "com.example.app"}, args...))
	cmd.SetContext(context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Transport: testkit.RoundTripFunc(w.serve)}))
	err := cmd.Execute()
	var results []authdoctor.CheckResult
	if uerr := json.Unmarshal(stdout.Bytes(), &results); uerr != nil {
		t.Fatalf("stdout is not the check list: %v (%s)", uerr, stdout.String())
	}
	return results, err
}

func failed(t *testing.T, results []authdoctor.CheckResult) (int, authdoctor.CheckResult) {
	t.Helper()
	for i, r := range results {
		if !r.Passed {
			return i, r
		}
	}
	t.Fatalf("every check passed: %+v", results)
	return 0, authdoctor.CheckResult{}
}

func TestDoctor_hungConnection_isBoundedAndExits50(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wire  *wire
		args  []string
		check int
		want  time.Duration
	}{
		{"token, default deadline", &wire{token: []step{hang}}, nil, 1, time.Minute},
		{"token, --timeout", &wire{token: []step{hang}}, []string{"--timeout", "2s"}, 1, 2 * time.Second},
		{"token body, --timeout", &wire{token: []step{stallBody}}, []string{"--timeout", "2s"}, 1, 2 * time.Second},
		{"scope check token, --timeout", &wire{token: []step{nil, hang}}, []string{"--timeout", "2s"}, 2, 2 * time.Second},
		{"reporting token, --timeout", &wire{token: []step{nil, nil, hang}}, []string{"--timeout", "2s"}, 3, 2 * time.Second},
		{"package check token, --timeout", &wire{token: []step{nil, nil, nil, hang}}, []string{"--timeout", "2s"}, 4, 2 * time.Second},
		{"edits.insert, default deadline", &wire{insert: []step{hang}}, nil, 4, time.Minute},
		{"edits.insert, --timeout", &wire{insert: []step{hang}}, []string{"--timeout", "2s"}, 4, 2 * time.Second},
		{"edits.insert body, --timeout", &wire{insert: []step{stallBody}}, []string{"--timeout", "2s"}, 4, 2 * time.Second},
		{"edits.delete, --timeout", &wire{remove: []step{hang}}, []string{"--timeout", "2s"}, 4, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				results, err := runWired(t, t.Context(), tc.wire, tc.args...)
				if got := time.Since(start); got != tc.want {
					t.Errorf("took %v, want %v", got, tc.want)
				}
				i, r := failed(t, results)
				if i != tc.check || r.ExitCode != 50 || exit.For(err) != 50 {
					t.Errorf("check %d failed with %+v, command exit %d; want check %d and exit 50", i, r, exit.For(err), tc.check)
				}
				if !strings.Contains(r.Hint, "network failure") {
					t.Errorf("hint = %q, want it to name a network failure", r.Hint)
				}
			})
		})
	}
}

func TestDoctor_tokenFailure_exitCode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		step       step
		want       int
		hint       string
		blamesCred bool
	}{
		{"dns", fail(noSuchHost), 50, "network failure", false},
		{"reset", fail(reset), 50, "network failure", false},
		{"500", answer(http.StatusInternalServerError, `oops`), 40, "HTTP 500", false},
		{"503", answer(http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`), 40, "HTTP 503", false},
		{"429", answer(http.StatusTooManyRequests, `{}`), 60, "HTTP 429", false},
		{"refused", refusal, 10, "refused", true},
		{"unauthorized", answer(http.StatusUnauthorized, `{"error":"invalid_client"}`), 10, "refused", true},
	} {
		for i, name := range []string{"mint", "scope", "reporting", "package"} {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				w := &wire{token: make([]step, i+1)}
				w.token[i] = tc.step
				results, err := runWired(t, t.Context(), w)
				at, r := failed(t, results)
				if at != i+1 || r.ExitCode != tc.want || exit.For(err) != tc.want {
					t.Errorf("check %d failed with %+v, command exit %d; want check %d and exit %d", at, r, exit.For(err), i+1, tc.want)
				}
				if !strings.Contains(r.Hint, tc.hint) || strings.Contains(r.Hint, "revoked") != tc.blamesCred {
					t.Errorf("hint = %q, want %q in it, key advice %v", r.Hint, tc.hint, tc.blamesCred)
				}
				for _, s := range results[at+1:] {
					if !s.Skipped {
						t.Errorf("check after the failure ran: %+v", s)
					}
				}
			})
		}
	}
}

func TestDoctor_retry_replaysTransientFailures(t *testing.T) {
	unavailable := answer(http.StatusServiceUnavailable, `{}`)
	for _, tc := range []struct {
		name string
		wire *wire
		want wire
	}{
		{"token dns then 503", &wire{token: []step{fail(noSuchHost), unavailable}}, wire{tokens: 6, inserts: 1, removes: 1}},
		{"token reset", &wire{token: []step{fail(reset)}}, wire{tokens: 5, inserts: 1, removes: 1}},
		{"token timeout", &wire{token: []step{hang}}, wire{tokens: 5, inserts: 1, removes: 1}},
		{"package check token 503", &wire{token: []step{nil, nil, nil, unavailable}}, wire{tokens: 5, inserts: 1, removes: 1}},
		{"edits.insert dns", &wire{insert: []step{fail(noSuchHost)}}, wire{tokens: 4, inserts: 2, removes: 1}},
		{"edits.delete 503", &wire{remove: []step{unavailable}}, wire{tokens: 4, inserts: 1, removes: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				results, err := runWired(t, t.Context(), tc.wire, "--retry", "2")
				if err != nil {
					t.Fatalf("err = %v, results %+v; want the retries to absorb the failure", err, results)
				}
				if tc.wire.tokens != tc.want.tokens || tc.wire.inserts != tc.want.inserts || tc.wire.removes != tc.want.removes {
					t.Errorf("sent %d tokens, %d inserts, %d deletes; want %d, %d, %d",
						tc.wire.tokens, tc.wire.inserts, tc.wire.removes, tc.want.tokens, tc.want.inserts, tc.want.removes)
				}
			})
		})
	}
}

func TestDoctor_retry_leavesTheRestAlone(t *testing.T) {
	refused := &wire{token: []step{refusal, refusal}}
	if _, err := runWired(t, t.Context(), refused, "--retry", "2"); exit.For(err) != 10 || refused.tokens != 1 {
		t.Errorf("refused token: exit %d after %d exchanges, want 10 after 1", exit.For(err), refused.tokens)
	}
	insert := &wire{insert: []step{answer(http.StatusServiceUnavailable, `{}`)}}
	if _, err := runWired(t, t.Context(), insert, "--retry", "2"); exit.For(err) != 40 || insert.inserts != 1 {
		t.Errorf("edits.insert 503: exit %d after %d inserts, want 40 after 1", exit.For(err), insert.inserts)
	}
}

func TestDoctor_interrupt_stopsAHungTokenExchange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		time.AfterFunc(time.Second, func() { cancel(errors.New("interrupted")) })
		start := time.Now()
		_, err := runWired(t, ctx, &wire{token: []step{hang, hang, hang}}, "--retry", "2")
		if got := time.Since(start); err == nil || got != time.Second {
			t.Errorf("err = %v after %v, want a failure at the interrupt (1s)", err, got)
		}
		time.Sleep(never)
	})
}
