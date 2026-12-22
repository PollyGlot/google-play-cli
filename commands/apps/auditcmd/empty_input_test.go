package auditcmd_test

import (
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/apps/auditcmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

func TestRun_emptyPackageArgument_exit2_noNetwork(t *testing.T) {
	for name, packages := range map[string][]string{
		"alone":                {""},
		"blank":                {"  "},
		"next to a named app":  {"com.example.a", ""},
		"several, none usable": {"", "\t"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := auditFake(t, searchTwoApps, map[string]appFixture{
				"com.example.a": {tracksBody: cleanTracks, listingsBody: twoLocales},
			})
			rc, _ := newRC(t, fake)
			report, err := auditcmd.Run(rc, auditcmd.Input{Packages: packages})
			if err == nil {
				t.Fatalf("Run = nil error with report %+v, want the empty argument refused", report)
			}
			if code := exit.For(err); code != 2 {
				t.Errorf("exit = %d, want 2; err=%v", code, err)
			}
			if !strings.Contains(err.Error(), "empty") {
				t.Errorf("err = %v, want it to say the argument is empty", err)
			}
			if len(fake.Calls()) != 0 || fake.TokenExchanges() != 0 {
				t.Errorf("must not reach the network; calls=%v tokens=%d", fake.Calls(), fake.TokenExchanges())
			}
		})
	}
}

func TestRun_emptyPackageArgument_isRefusedBeforeTheAccountIsNeeded(t *testing.T) {
	rc, _ := newRC(t, auditFake(t, "", nil))
	rc.Account = nil
	_, err := auditcmd.Run(rc, auditcmd.Input{Packages: []string{""}})
	if code := exit.For(err); code != 2 {
		t.Errorf("exit = %d, want 2; err=%v", code, err)
	}
}

func TestRun_discoveryWithoutAnyApp_exit2(t *testing.T) {
	for _, body := range []string{`{}`, `{"apps":[]}`, `{"apps":[{"name":"apps/x"}]}`} {
		rc, _ := newRC(t, auditFake(t, body, nil))
		_, err := auditcmd.Run(rc, auditcmd.Input{})
		if code := exit.For(err); code != 2 {
			t.Errorf("%s: exit = %d, want 2; err=%v", body, code, err)
		}
	}
}
