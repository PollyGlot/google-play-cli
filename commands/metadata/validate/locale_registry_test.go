package validatecmd_test

import (
	"bytes"
	"strings"
	"testing"

	validatecmd "github.com/PollyGlot/google-play-cli/v2/commands/metadata/validate"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/listing"
)

func validateLocale(t *testing.T, code string, allow ...string) (string, error) {
	t.Helper()
	dir := writeTree(t, listing.Tree{code: completeListing(code)})
	rc, _ := newRC(t)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	_, err := validatecmd.Run(rc, validatecmd.Input{Dir: dir, AllowLocale: allow})
	return stderr.String(), err
}

func TestRun_listedLocaleOnceRefused_passesSilently(t *testing.T) {
	for _, code := range []string{"iw-IL", "no-NO", "ms-MY", "gu", "fa-AE", "fa-AF", "fa-IR"} {
		stderr, err := validateLocale(t, code)
		if err != nil {
			t.Errorf("%s: Run: %v", code, err)
		}
		if stderr != "" {
			t.Errorf("%s: stderr = %q, want nothing", code, stderr)
		}
	}
}

func TestRun_unlistedLocale_passesWithAWarning(t *testing.T) {
	for code, equivalent := range map[string]string{
		"he-IL": "iw-IL", "nb-NO": "no-NO", "gu-IN": "gu",
		"de-AT": "", "de-CH": "", "fr-CH": "", "uz": "", "zu": "",
	} {
		stderr, err := validateLocale(t, code)
		if err != nil {
			t.Errorf("%s: Run: %v", code, err)
		}
		if strings.Count(stderr, "warning: ") != 1 || !strings.Contains(stderr, `"`+code+`"`) {
			t.Errorf("%s: stderr = %q, want one warning naming the locale", code, stderr)
		}
		if got := strings.Contains(stderr, "the listed code is"); got != (equivalent != "") {
			t.Errorf("%s: stderr = %q, suggests an equivalent = %v, want %v", code, stderr, got, equivalent != "")
		}
		if equivalent != "" && !strings.Contains(stderr, `the listed code is "`+equivalent+`"`) {
			t.Errorf("%s: stderr = %q, want it to suggest %q", code, stderr, equivalent)
		}
	}
}

func TestRun_unlistedLocaleAllowed_isSilent(t *testing.T) {
	stderr, err := validateLocale(t, "he-IL", "he-IL")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing: --allow-locale names the code", stderr)
	}
}
