package doctor_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestDoctor_emptyPackageValue_isUsageError_beforeAnyCheck(t *testing.T) {
	for _, values := range [][]string{
		{"com.example.app,,com.example.other"},
		{""},
		{" "},
		{"com.example.app", ""},
		{`""`},
	} {
		t.Run(strings.Join(values, "|"), func(t *testing.T) {
			boot := newBoot(t)
			seedActiveAccount(t, boot, signedSAJSON(t))
			fake := testkit.NewFake()

			var stdout, stderr bytes.Buffer
			args := []string{"--output", "json"}
			for _, v := range values {
				args = append(args, "--package", v)
			}
			err := runCmd(t, boot, ctxWithRT(fake), &stdout, &stderr, args...)
			if got := exit.For(err); got != 2 {
				t.Fatalf("exit.For(err) = %d, want 2; err=%v", got, err)
			}
			if msg := err.Error(); !strings.Contains(msg, "--package") || !strings.Contains(msg, "empty") {
				t.Errorf("error %q does not name the empty --package value", msg)
			}
			if calls := fake.Calls(); len(calls) != 0 {
				t.Errorf("checks ran before the usage error: %+v", calls)
			}
			if strings.Contains(stdout.String(), `"passed"`) {
				t.Errorf("check results printed before the usage error:\n%s", stdout.String())
			}
		})
	}
}
