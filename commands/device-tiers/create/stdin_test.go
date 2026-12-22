package create_test

import (
	"os"
	"strings"
	"testing"

	createcmd "github.com/PollyGlot/google-play-cli/v2/commands/device-tiers/create"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

type unreadableStdin struct{ t *testing.T }

func (s unreadableStdin) Read([]byte) (int, error) {
	s.t.Error("stdin was read: on a terminal this waits forever")
	return 0, os.ErrClosed
}

func TestRun_noFileOnATerminal_exit2(t *testing.T) {
	outputtest.ForceTerminal(t, true)
	for _, file := range []string{"", "  "} {
		for _, dryRun := range []bool{true, false} {
			fake := newFake()
			rc := newRC(t, fake)
			rc.Stdin = unreadableStdin{t}
			_, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: file, DryRun: dryRun})
			if got := exitOf(t, err); got != 2 {
				t.Errorf("file=%q dryRun=%v: exit = %d, want 2; err=%v", file, dryRun, got, err)
			}
			if err != nil && !strings.Contains(err.Error(), "--file <path>") {
				t.Errorf("err = %v, want it to name --file", err)
			}
			if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
				t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
			}
		}
	}
}

func TestRun_explicitDashReadsATerminal(t *testing.T) {
	outputtest.ForceTerminal(t, true)
	rc := newRC(t, newFake())
	rc.Stdin = strings.NewReader(`{"deviceGroups":[]}`)
	if _, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", File: "-", DryRun: true}); err != nil {
		t.Errorf("Run: %v, want --file - to read stdin whatever it is", err)
	}
}

func TestRun_pipedStdinIsRead(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := w.WriteString(`{"deviceGroups":[]}`); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	rc := newRC(t, newFake())
	rc.Stdin = r
	if _, err := createcmd.Run(rc, createcmd.Input{Package: "com.example.app", DryRun: true}); err != nil {
		t.Errorf("Run: %v, want the piped body accepted", err)
	}
}
