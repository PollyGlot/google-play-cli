package sharing_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/sharing"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func TestWire(t *testing.T) {
	ctx := context.Background()
	const pkg = "com.example.app"
	artifact := filepath.Join(t.TempDir(), "app.bin")
	if err := os.WriteFile(artifact, []byte("PK\x03\x04 artifact bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	sends := []testkit.Send{
		{Name: "UploadAPK", Fn: func(hc *http.Client) (any, error) {
			v, raw, err := sharing.UploadAPK(ctx, hc, pkg, artifact)
			return []any{v, raw}, err
		}},
		{Name: "UploadBundle", Fn: func(hc *http.Client) (any, error) {
			v, raw, err := sharing.UploadBundle(ctx, hc, pkg, artifact)
			return []any{v, raw}, err
		}},
	}
	testkit.Golden(t, "wire.golden", []byte(testkit.Exchanges(sends, testkit.AnswerOK, testkit.AnswerDenied, testkit.AnswerMalformed)))
}
