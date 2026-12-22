package edits_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestWithEdit_failedStagedWrite(t *testing.T) {
	cases := []struct {
		name      string
		opts      edits.Options
		code      exit.Code
		retryable bool
	}{
		{"discarded implicit Edit", edits.Options{}, exit.CodeUpstreamUnavailable, true},
		{"kept implicit Edit", edits.Options{KeepOnFailure: true}, exit.CodeUpstreamUnavailable, true},
		{"explicit Edit", edits.Options{ExplicitEditID: "edit-9"}, exit.CodeWriteOutcomeUnknown, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hc := &http.Client{Transport: testkit.NewFake(func(c testkit.Call) (int, string, bool) {
				switch {
				case strings.HasPrefix(c.Path, "/upload/"):
					return http.StatusServiceUnavailable, `{"error":{"message":"backend error"}}`, true
				case c.Method == http.MethodPost:
					return http.StatusOK, `{"id":"edit-1"}`, true
				}
				return http.StatusNoContent, "", true
			})}
			err := edits.WithEdit(context.Background(), hc, commitPkg, tc.opts, func(editID string) error {
				_, err := images.Upload(context.Background(), hc, commitPkg, editID, "en-US", "icon", testkit.PNG(1, 1), "")
				return err
			})
			if d := exit.Classify(err); d.Code != tc.code || d.Retryable != tc.retryable || d.ExitCode != 40 {
				t.Errorf("%s retryable=%v exit=%d, want %s retryable=%v exit=40 (err = %v)", d.Code, d.Retryable, d.ExitCode, tc.code, tc.retryable, err)
			}
		})
	}
}
