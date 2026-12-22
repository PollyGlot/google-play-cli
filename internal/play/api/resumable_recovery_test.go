package api_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

func repeat(n int, s ...step) []step {
	var out []step
	for range n {
		out = append(out, s...)
	}
	return out
}

func assertBackoffCurve(t *testing.T, waits []time.Duration, attempts ...int) {
	t.Helper()
	if len(waits) != len(attempts) {
		t.Fatalf("waits = %v, want %d of them (attempts %v)", waits, len(attempts), attempts)
	}
	for i, k := range attempts {
		ceil := 500 * time.Millisecond
		for j := 0; j < k && ceil < 30*time.Second; j++ {
			ceil *= 2
		}
		ceil = min(ceil, 30*time.Second)
		if waits[i] < ceil/2 || waits[i] > ceil {
			t.Errorf("wait #%d = %v, want attempt-%d backoff in [%v, %v]", i, waits[i], k, ceil/2, ceil)
		}
	}
}

func TestResumable_lostFinalResponse_probeReturnsResourceOnce(t *testing.T) {
	size := 2048
	rt := &resumeRT{t: t, putSteps: []step{
		{status: 0},
		{status: 200, body: `{"versionCode":11}`},
	}}
	body, status, err := run(t, rt, size)
	if err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	if status != 200 || string(body) != `{"versionCode":11}` {
		t.Fatalf("got status=%d body=%q, want the probe's resource", status, body)
	}
	if len(rt.puts) != 2 {
		t.Fatalf("PUT count = %d, want 2 (chunk, probe): a finished upload must not be re-sent", len(rt.puts))
	}
	if rt.puts[1].contentRange != "bytes */2048" {
		t.Errorf("second PUT = %q, want the probe", rt.puts[1].contentRange)
	}
	assertBackoffCurve(t, rt.waits, 0)
}

func TestResumable_finalBodyCut_probeReturnsResource(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: []step{
		{status: 200, body: `{"versionCode":12}`, cutBody: true},
		{status: 200, body: `{"versionCode":12}`},
	}}
	body, _, err := run(t, rt, 1024)
	if err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	if string(body) != `{"versionCode":12}` {
		t.Fatalf("body = %q, want the whole resource from the probe", body)
	}
	if len(rt.puts) != 2 {
		t.Fatalf("PUT count = %d, want 2 (chunk, probe)", len(rt.puts))
	}
}

func TestResumable_transportErrorsEverywhere_stallBoundTerminates(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 0}, step{status: 0})}
	_, _, err := run(t, rt, 4096)
	if err == nil {
		t.Fatal("expected the stall bound to fail the upload")
	}
	if got := exit.For(err); got != 50 {
		t.Errorf("exit.For = %d, want 50; err=%v", got, err)
	}
	if len(rt.puts) != 9 {
		t.Fatalf("PUT count = %d, want 9 (chunk + 8 probes: no bytes sent before the server confirms an offset)", len(rt.puts))
	}
	assertBackoffCurve(t, rt.waits, 0, 1, 2, 3, 4, 5, 6, 7)
}

func TestResumable_transportErrorNoProgress_stallBoundTerminates(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 0}, step{status: 308})}
	_, _, err := run(t, rt, 4096)
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "accepted no further bytes") {
		t.Fatalf("err = %v, want the no-progress stall error", err)
	}
	var cause *net0Error
	if !errors.As(err, &cause) {
		t.Errorf("stall error %v lost its transport cause", err)
	}
	if got := exit.For(err); got != 50 {
		t.Errorf("exit.For = %d, want 50", got)
	}
	if len(rt.puts) != 16 {
		t.Fatalf("PUT count = %d, want 16", len(rt.puts))
	}
	assertBackoffCurve(t, rt.waits, 0, 1, 2, 3, 4, 5, 6, 7)
}

func TestResumable_5xxNoProgress_stallBoundTerminates(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 503}, step{status: 308})}
	_, _, err := run(t, rt, 4096)
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 503 || !strings.Contains(apiErr.Message, "upstream 5xx") {
		t.Fatalf("err = %v, want the 5xx stall error", err)
	}
	if got := exit.For(err); got != 40 {
		t.Errorf("exit.For = %d, want 40", got)
	}
	if len(rt.puts) != 16 {
		t.Fatalf("PUT count = %d, want 16", len(rt.puts))
	}
	assertBackoffCurve(t, rt.waits, 0, 1, 2, 3, 4, 5, 6, 7)
}

func TestResumable_308NoProgress_stallBoundTerminates(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 308})}
	_, _, err := run(t, rt, 4096)
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 308 {
		t.Fatalf("err = %v, want the 308 stall error", err)
	}
	if len(rt.puts) != 8 {
		t.Fatalf("PUT count = %d, want 8", len(rt.puts))
	}
	assertBackoffCurve(t, rt.waits, 1, 2, 3, 4, 5, 6, 7)
}

func TestResumable_probe403AfterTransportError_isImmediate(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: []step{
		{status: 0},
		{status: 403, body: `{"error":{"message":"denied"}}`},
	}}
	_, _, err := run(t, rt, 4096)
	if got := exit.For(err); got != 11 {
		t.Fatalf("exit.For = %d, want 11; err=%v", got, err)
	}
	if len(rt.puts) != 2 {
		t.Fatalf("PUT count = %d, want 2 (chunk, probe)", len(rt.puts))
	}
}

func TestResumable_progressResetsBackoff(t *testing.T) {
	size := api.ResumableChunkSize + 300
	rt := &resumeRT{t: t, putSteps: []step{
		{status: 500}, {status: 308},
		{status: 500}, {status: 308, rng: "bytes=0-8388607"},
		{status: 500}, {status: 308, rng: "bytes=0-8388607"},
		{status: 200, body: `{"versionCode":1}`},
	}}
	if _, _, err := run(t, rt, size); err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	assertBackoffCurve(t, rt.waits, 0, 1, 0)
}

func TestResumable_stalledChunk_isCutAndResumed(t *testing.T) {
	size := api.ResumableChunkSize + 300
	rt := &resumeRT{t: t, putSteps: []step{
		{hang: true},
		{status: 308, rng: "bytes=0-8388607"},
		{status: 200, body: `{"versionCode":4}`},
	}}
	start := time.Now()
	body, _, err := runCtx(t, context.Background(), rt, size, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	if string(body) != `{"versionCode":4}` {
		t.Fatalf("body = %q", body)
	}
	if len(rt.puts) != 3 {
		t.Fatalf("PUT count = %d, want 3 (stalled chunk, probe, chunk 2)", len(rt.puts))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("upload took %v: the chunk bound did not cut the stall", d)
	}
}

func TestResumable_canceledCtx_stopsAtOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 0}, step{status: 0})}
	rt.onPut = func(i int) {
		if i == 0 {
			cancel()
		}
	}
	_, _, err := runCtx(t, ctx, rt, 4096, time.Minute)
	if err == nil {
		t.Fatal("expected an error on a canceled upload")
	}
	if got := exit.For(err); got != 50 {
		t.Errorf("exit.For = %d, want 50", got)
	}
	if len(rt.puts) != 1 || len(rt.waits) != 0 {
		t.Fatalf("PUTs = %d, waits = %v; want 1 PUT and no backoff after cancel", len(rt.puts), rt.waits)
	}
}

func TestResumable_canceledDuringBackoff_skipsProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rt := &resumeRT{t: t, putSteps: []step{{status: 500}, {status: 308}}}
	rt.onPut = func(i int) {
		if i == 0 {
			cancel()
		}
	}
	_, _, err := runCtx(t, ctx, rt, 4096, time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(rt.puts) != 1 {
		t.Fatalf("PUT count = %d, want 1 (no probe after cancel)", len(rt.puts))
	}
}

func TestResumable_chunkBodyReadUnderTimer_closeReleasesIt(t *testing.T) {
	rt := &resumeRT{t: t, putSteps: []step{{status: 200, body: `{"versionCode":8}`, ctxBody: true}}}
	body, _, err := run(t, rt, 1024)
	if err != nil {
		t.Fatalf("ResumableUpload: %v", err)
	}
	if string(body) != `{"versionCode":8}` {
		t.Fatalf("body = %q, want it read whole while the chunk timer is held", body)
	}
	if len(rt.ctxAtClose) == 0 || rt.ctxAtClose[0] != nil {
		t.Fatalf("chunk context at body close = %v, want still live until the body is closed", rt.ctxAtClose)
	}
	if len(rt.ctxs) != 1 || !errors.Is(rt.ctxs[0].Err(), context.Canceled) {
		t.Fatalf("chunk contexts = %v, want one, canceled once its body is closed", rt.ctxs)
	}
}

func assertChunkBound(t *testing.T, chunk context.Context, start time.Time, bound time.Duration) {
	t.Helper()
	deadline, ok := chunk.Deadline()
	if got := deadline.Sub(start); !ok || got < bound || got > bound+5*time.Second {
		t.Errorf("chunk deadline %v after start (set %t), want the %v bound of this upload", got, ok, bound)
	}
}

func TestResumable_parallelUploadsKeepTheirOwnTiming(t *testing.T) {
	t.Parallel()
	t.Run("short chunk bound", func(t *testing.T) {
		t.Parallel()
		rt := &resumeRT{t: t, putSteps: []step{
			{hang: true},
			{status: 308, rng: "bytes=0-8388607"},
			{status: 200, body: `{"versionCode":4}`},
		}}
		start := time.Now()
		if _, _, err := runCtx(t, context.Background(), rt, api.ResumableChunkSize+300, 50*time.Millisecond); err != nil {
			t.Fatalf("ResumableUpload: %v", err)
		}
		assertChunkBound(t, rt.ctxs[0], start, 50*time.Millisecond)
		assertBackoffCurve(t, rt.waits, 0)
	})
	t.Run("long chunk bound", func(t *testing.T) {
		t.Parallel()
		rt := &resumeRT{t: t, putSteps: repeat(8, step{status: 503}, step{status: 308})}
		start := time.Now()
		_, _, err := runCtx(t, context.Background(), rt, 4096, time.Minute)
		var apiErr *api.Error
		if !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "upstream 5xx") {
			t.Fatalf("err = %v, want the 5xx stall error", err)
		}
		assertChunkBound(t, rt.ctxs[0], start, time.Minute)
		assertBackoffCurve(t, rt.waits, 0, 1, 2, 3, 4, 5, 6, 7)
	})
}
