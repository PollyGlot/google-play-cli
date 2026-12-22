package submit_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	submitcmd "github.com/PollyGlot/google-play-cli/v2/commands/appstore/submit"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

type unreadableStdin struct{ t *testing.T }

func (s unreadableStdin) Read([]byte) (int, error) {
	s.t.Error("stdin was read: on a terminal this waits forever")
	return 0, os.ErrClosed
}

func TestRun_nonObjectBody_exit2_noNetwork(t *testing.T) {
	for _, body := range []string{`[]`, `null`, `"app"`, `42`, `true`} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s dryRun=%v", body, dryRun), func(t *testing.T) {
				fake := newFake(200, `{}`)
				_, err := submitcmd.Run(newRC(t, fake, " "+body+"\n"), submitcmd.Input{
					StorePackage: "s", Package: "com.example.app", DryRun: dryRun, Confirm: !dryRun,
				})
				assertExit(t, err, 2)
				if err != nil && !strings.Contains(err.Error(), "JSON object") {
					t.Errorf("err = %v, want it to name the expected JSON object", err)
				}
				if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
					t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
				}
			})
		}
	}
}

func TestRun_noFileOnATerminal_exit2(t *testing.T) {
	outputtest.ForceTerminal(t, true)
	for _, file := range []string{"", "  "} {
		for _, dryRun := range []bool{true, false} {
			fake := newFake(200, `{}`)
			rc := newRC(t, fake, "")
			rc.Stdin = unreadableStdin{t}
			_, err := submitcmd.Run(rc, submitcmd.Input{
				StorePackage: "s", Package: "com.example.app", File: file, DryRun: dryRun, Confirm: !dryRun,
			})
			assertExit(t, err, 2)
			if err != nil && !strings.Contains(err.Error(), "stdin is a terminal: pass --file <path>") {
				t.Errorf("err = %v, want it to name the terminal and --file", err)
			}
			if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
				t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
			}
		}
	}
}

func TestRun_explicitDashReadsATerminal(t *testing.T) {
	outputtest.ForceTerminal(t, true)
	_, err := submitcmd.Run(newRC(t, newFake(0, ""), `{}`), submitcmd.Input{
		StorePackage: "s", Package: "com.example.app", File: "-", DryRun: true,
	})
	if err != nil {
		t.Errorf("Run: %v, want --file - to read stdin whatever it is", err)
	}
}

func TestRun_pipedStdinIsRead(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := w.WriteString(`{}`); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	rc := newRC(t, newFake(0, ""), "")
	rc.Stdin = r
	if _, err := submitcmd.Run(rc, submitcmd.Input{StorePackage: "s", Package: "com.example.app", DryRun: true}); err != nil {
		t.Errorf("Run: %v, want the piped body accepted", err)
	}
}
