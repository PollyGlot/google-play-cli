package ifexists_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/ifexists"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
)

func parse(t *testing.T, allowed []ifexists.Policy, args ...string) (ifexists.Policy, *cobra.Command, error) {
	t.Helper()
	var p ifexists.Policy
	cmd := &cobra.Command{Use: "x", RunE: func(*cobra.Command, []string) error { return nil }}
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	ifexists.Register(cmd, &p, "track", allowed...)
	cmd.SetArgs(args)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	return p, cmd, err
}

var skipFail = []ifexists.Policy{ifexists.Skip, ifexists.Fail}

func TestRegister_defaultIsFail(t *testing.T) {
	p, cmd, err := parse(t, skipFail)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p != ifexists.Fail {
		t.Errorf("unset policy = %q, want fail", p)
	}
	if got := cmd.Flags().Lookup(ifexists.Name).DefValue; got != "fail" {
		t.Errorf("DefValue = %q, want fail", got)
	}
}

func TestRegister_parsesAllowedValue(t *testing.T) {
	p, _, err := parse(t, skipFail, "--if-exists", "skip")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p != ifexists.Skip {
		t.Errorf("policy = %q, want skip", p)
	}
}

func TestRegister_rejectsValueOutsideAllowedSet(t *testing.T) {
	for _, v := range []string{"update", "bogus", "SKIP"} {
		_, _, err := parse(t, skipFail, "--if-exists", v)
		if err == nil || !strings.Contains(err.Error(), "skip or fail") {
			t.Errorf("--if-exists %s: err = %v, want a parse error naming skip or fail", v, err)
		}
	}
}

func TestRegister_updateAllowedWhereOffered(t *testing.T) {
	p, _, err := parse(t, []ifexists.Policy{ifexists.Skip, ifexists.Update, ifexists.Fail}, "--if-exists", "update")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p != ifexists.Update {
		t.Errorf("policy = %q, want update", p)
	}
}

func TestRegister_typeAndUsageFollowAllowedSet(t *testing.T) {
	_, cmd, _ := parse(t, skipFail)
	f := cmd.Flags().Lookup(ifexists.Name)
	if got := f.Value.Type(); got != "skip|fail" {
		t.Errorf("Type() = %q, want skip|fail", got)
	}
	if strings.Contains(f.Usage, "update") {
		t.Errorf("usage mentions update on a skip|fail command: %q", f.Usage)
	}
	if !strings.Contains(f.Usage, "track") {
		t.Errorf("usage does not name the resource: %q", f.Usage)
	}
}

func TestRegister_flagIsExperimental(t *testing.T) {
	_, cmd, _ := parse(t, skipFail)
	if !kernel.IsExperimentalFlag(cmd, cmd.Flags().Lookup(ifexists.Name)) {
		t.Error("--if-exists is not classified Experimental")
	}
}

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		in   ifexists.Policy
		want ifexists.Policy
		code int
	}{
		{"", ifexists.Fail, 0},
		{ifexists.Skip, ifexists.Skip, 0},
		{ifexists.Fail, ifexists.Fail, 0},
		{ifexists.Update, "", 2},
		{"bogus", "", 2},
	} {
		got, err := ifexists.Check(tc.in, skipFail...)
		if code := exit.For(err); code != tc.code {
			t.Errorf("Check(%q): exit %d, want %d (err=%v)", tc.in, code, tc.code, err)
		}
		if err == nil && got != tc.want {
			t.Errorf("Check(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if err != nil && !strings.Contains(err.Error(), "skip or fail") {
			t.Errorf("Check(%q) error %q does not name skip or fail", tc.in, err)
		}
	}
}
