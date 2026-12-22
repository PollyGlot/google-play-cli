package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PollyGlot/google-play-cli/v2/internal/apihint"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

const throttledBody = `{"error":{"code":429,"message":"Too many requests"}}`

func contentRanges(puts []putRecord) []string {
	out := make([]string, len(puts))
	for i, p := range puts {
		out[i] = p.contentRange
	}
	return out
}

func assertRanges(t *testing.T, puts []putRecord, want ...string) {
	t.Helper()
	if got := contentRanges(puts); !slices.Equal(got, want) {
		t.Fatalf("PUT ranges = %q, want %q", got, want)
	}
}

func TestResumable_throttledMidUpload_resumesFromConfirmedOffset(t *testing.T) {
	for _, status := range []int{http.StatusRequestTimeout, http.StatusTooManyRequests} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			rt := &resumeRT{t: t, putSteps: []step{
				{status: 308, rng: "bytes=0-8388607"},
				{status: status, after: "7", body: throttledBody},
				{status: 308, rng: "bytes=0-8650751"},
				{status: 200, body: `{"versionCode":21}`},
			}}
			body, _, err := run(t, rt, 2*api.ResumableChunkSize)
			if err != nil {
				t.Fatalf("ResumableUpload: %v", err)
			}
			if string(body) != `{"versionCode":21}` {
				t.Errorf("body = %q", body)
			}
			assertRanges(t, rt.puts,
				"bytes 0-8388607/16777216",
				"bytes 8388608-16777215/16777216",
				"bytes */16777216",
				"bytes 8650752-16777215/16777216",
			)
			if !slices.Equal(rt.waits, []time.Duration{7 * time.Second}) {
				t.Errorf("waits = %v, want the server's Retry-After of 7s", rt.waits)
			}
		})
	}
}

func TestResumable_throttledProbe_waitsAndAsksAgainBeforeSendingBytes(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: []step{
		{status: 429, after: "2", body: throttledBody},
		{status: 429, after: "5", body: throttledBody},
		{status: 308, rng: "bytes=0-1023"},
		{status: 200, body: `{"versionCode":22}`},
	}}
	if _, _, err := run(t, rt, 4096); err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	assertRanges(t, rt.puts, "bytes 0-4095/4096", "bytes */4096", "bytes */4096", "bytes 1024-4095/4096")
	if !slices.Equal(rt.waits, []time.Duration{2 * time.Second, 5 * time.Second}) {
		t.Errorf("waits = %v, want [2s 5s]", rt.waits)
	}
}

func TestResumable_throttled_retryAfterIsCappedAndOptional(t *testing.T) {
	throttleOnce := func(t *testing.T, after string) []time.Duration {
		t.Helper()
		rt := &resumeRT{t: t, putSteps: []step{
			{status: 429, after: after, body: throttledBody},
			{status: 308},
			{status: 200, body: `{}`},
		}}
		if _, _, err := run(t, rt, 4096); err != nil {
			t.Fatalf("ResumableUpload: %v", err)
		}
		return rt.waits
	}
	if waits := throttleOnce(t, "3600"); !slices.Equal(waits, []time.Duration{30 * time.Second}) {
		t.Errorf("waits = %v, want an hour capped at 30s", waits)
	}
	assertBackoffCurve(t, throttleOnce(t, ""), 0)
	assertBackoffCurve(t, throttleOnce(t, "soon"), 0)
}

func TestResumable_throttledWithoutProgress_endsAsRateLimit(t *testing.T) {
	throttled := step{status: 429, body: throttledBody}
	for name, tc := range map[string]struct {
		steps []step
		puts  int
	}{
		"chunks refused, probes answered": {repeat(8, throttled, step{status: 308}), 16},
		"everything refused":              {repeat(9, throttled), 9},
	} {
		t.Run(name, func(t *testing.T) {
			rt := &resumeRT{t: t, putSteps: tc.steps}
			_, _, err := run(t, rt, 4096)
			d := exit.Classify(err)
			if d.ExitCode != 60 || d.Code != exit.CodeRateLimitExceeded || !d.Retryable {
				t.Errorf("got exit %d %s retryable=%v, want exit 60 RATE_LIMIT_EXCEEDED retryable; err=%v", d.ExitCode, d.Code, d.Retryable, err)
			}
			if !strings.Contains(d.Message, "Too many requests") {
				t.Errorf("message = %q, want Google's text kept", d.Message)
			}
			if len(rt.puts) != tc.puts {
				t.Errorf("PUT count = %d, want %d", len(rt.puts), tc.puts)
			}
			assertBackoffCurve(t, rt.waits, 0, 1, 2, 3, 4, 5, 6, 7)
		})
	}
}

func TestResumable_expiredSession_saysToRunTheUploadAgain(t *testing.T) {
	gone := step{status: 404, body: `{"error":{"code":404,"message":"Upload session not found"}}`}
	for name, steps := range map[string][]step{
		"on a chunk": {gone},
		"on a probe": {{status: 503}, gone},
	} {
		t.Run(name, func(t *testing.T) {
			rt := &resumeRT{t: t, putSteps: steps}
			_, _, err := run(t, rt, 4096)
			d := exit.Classify(err)
			if d.ExitCode != 60 || d.Code != exit.CodeUploadSessionExpired || !d.Retryable {
				t.Errorf("got exit %d %s retryable=%v, want exit 60 UPLOAD_SESSION_EXPIRED retryable; err=%v", d.ExitCode, d.Code, d.Retryable, err)
			}
			for _, want := range []string{"session expired", "run the upload again", "Upload session not found"} {
				if !strings.Contains(d.Message, want) {
					t.Errorf("message = %q, want it to contain %q", d.Message, want)
				}
			}
			var missing *apihint.PackageNotFoundError
			if errors.As(apihint.ForPackage("com.example.app", err), &missing) {
				t.Errorf("hint = %v, want no missing-package hint on an expired session", missing)
			}
			if len(rt.puts) != len(steps) {
				t.Errorf("PUT count = %d, want %d (an expired session is final)", len(rt.puts), len(steps))
			}
		})
	}
}

func TestResumable_404OpeningTheSession_isNotAnExpiredSession(t *testing.T) {
	rt := &resumeRT{t: t, initStatus: 404, initBody: `{"error":{"code":404,"message":"No application was found"}}`}
	_, _, err := run(t, rt, 4096)
	d := exit.Classify(err)
	if d.ExitCode != 20 || d.Code != exit.CodeValidationFailed {
		t.Errorf("got exit %d %s, want exit 20 VALIDATION_FAILED; err=%v", d.ExitCode, d.Code, err)
	}
	if strings.Contains(d.Message, "session expired") {
		t.Errorf("message = %q, blames a session that never opened", d.Message)
	}
}
