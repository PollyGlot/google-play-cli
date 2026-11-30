package auditcmd

import "testing"

func TestSweepFailedError_neverExitsZero(t *testing.T) {
	e := newSweepFailedError(Report{Errors: []SweepError{{Package: "com.example.a", ExitCode: 0}}})
	if got := e.ExitCode(); got != 1 {
		t.Errorf("ExitCode = %d, want 1", got)
	}
}
