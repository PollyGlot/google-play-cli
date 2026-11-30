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
		"no Coder in the chain exits 1":     {[]error{errors.New("boom")}, 1},
		"a Coder reporting 0 still exits 1": {[]error{codedError(0)}, 1},
		"non-retryable wins":                {[]error{codedError(50), errors.New("boom")}, 1},
		"first retryable, 50 then 40":       {[]error{nil, codedError(50), codedError(40)}, 50},
		"first retryable, 40 then 50":       {[]error{codedError(40), nil, codedError(50)}, 40},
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
