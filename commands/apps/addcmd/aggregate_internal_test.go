package addcmd

import (
	"errors"
	"strconv"
	"testing"
)

type codedError int

func (c codedError) Error() string { return "exit " + strconv.Itoa(int(c)) }
func (c codedError) ExitCode() int { return int(c) }

func TestAggregateError_codeComesFromTheFailures(t *testing.T) {
	if e := newAggregateError([]pkgResult{{pkg: "com.example.a"}}); e != nil {
		t.Fatalf("newAggregateError without a failure = %v, want nil", e)
	}
	for name, tc := range map[string]struct {
		errs []error
		want int
	}{
		"no Coder in the chain exits 1": {[]error{errors.New("boom")}, 1},
		"non-retryable wins":            {[]error{codedError(50), errors.New("boom")}, 1},
		"first retryable when all are":  {[]error{nil, codedError(50), codedError(40)}, 50},
	} {
		t.Run(name, func(t *testing.T) {
			results := make([]pkgResult, 0, len(tc.errs))
			for _, err := range tc.errs {
				results = append(results, pkgResult{pkg: "com.example.a", err: err})
			}
			if got := newAggregateError(results).ExitCode(); got != tc.want {
				t.Errorf("ExitCode = %d, want %d", got, tc.want)
			}
		})
	}
}
