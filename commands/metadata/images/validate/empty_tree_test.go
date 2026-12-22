package imagesvalidate_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	imagesvalidate "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/validate"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/imagetree"
	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/imagevalidate"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/images"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestRun_treeWithoutLocale_warnsAndPasses(t *testing.T) {
	for name, sub := range map[string]string{
		"empty directory":           "",
		"tree one level deeper":     "android/en-US/images",
		"locale without any image":  "en-US",
		"locale with an empty slot": "en-US/images/phoneScreenshots",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
			rc := newRC(t)
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			payload, err := imagesvalidate.Run(rc, imagesvalidate.Input{Dir: dir})
			if err != nil {
				t.Fatalf("Run: %v, want exit 0 with a warning", err)
			}
			got := stderr.String()
			if strings.Count(got, "warning: ") != 1 {
				t.Errorf("stderr = %q, want exactly one warning", got)
			}
			for _, want := range []string{dir, "<locale>/images/icon.png", "nothing was checked"} {
				if !strings.Contains(got, want) {
					t.Errorf("stderr = %q, want it to contain %q", got, want)
				}
			}
			want := "{\n  \"dir\": \"" + dir + "\",\n  \"slots\": 0,\n  \"images\": 0,\n  \"rulesVersion\": \"" +
				imagevalidate.RulesVersion + "\",\n  \"ok\": true\n}\n"
			if out := string(outputtest.RenderJSON(t, payload)); out != want {
				t.Errorf("json = %s, want the unchanged %s", out, want)
			}
		})
	}
}

func TestRun_treeWithAnImage_isSilent(t *testing.T) {
	dir := writeTree(t, imagetree.Tree{"en-US": {images.Icon: {testkit.PNG(512, 512)}}})
	rc := newRC(t)
	var stderr bytes.Buffer
	rc.Stderr = &stderr
	if _, err := imagesvalidate.Run(rc, imagesvalidate.Input{Dir: dir}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
}
