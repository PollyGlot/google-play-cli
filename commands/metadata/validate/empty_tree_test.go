package validatecmd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	validatecmd "github.com/PollyGlot/google-play-cli/v2/commands/metadata/validate"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/listing"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
)

func TestRun_treeWithoutLocale_warnsAndPasses(t *testing.T) {
	for name, sub := range map[string]string{
		"empty directory":            "",
		"tree one level deeper":      "android/en-US",
		"locale holding only images": "en-US/images",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
			rc, _ := newRC(t)
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			payload, err := validatecmd.Run(rc, validatecmd.Input{Dir: dir})
			if err != nil {
				t.Fatalf("Run: %v, want exit 0 with a warning", err)
			}
			got := stderr.String()
			if strings.Count(got, "warning: ") != 1 {
				t.Errorf("stderr = %q, want exactly one warning", got)
			}
			for _, want := range []string{dir, "<locale>/title.txt", "nothing was checked"} {
				if !strings.Contains(got, want) {
					t.Errorf("stderr = %q, want it to contain %q", got, want)
				}
			}
			want := "{\n  \"dir\": \"" + dir + "\",\n  \"locales\": [],\n  \"ok\": true\n}\n"
			if out := string(outputtest.RenderJSON(t, payload)); out != want {
				t.Errorf("json = %s, want the unchanged %s", out, want)
			}
		})
	}
}

func TestRun_treeWithALocale_isSilent(t *testing.T) {
	dir := writeTree(t, listing.Tree{"en-US": completeListing("en-US")})
	rc, _ := newRC(t)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	if _, err := validatecmd.Run(rc, validatecmd.Input{Dir: dir}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
}
