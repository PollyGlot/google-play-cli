package orchestrator

import (
	"encoding/json"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/metadata/diff"
	"github.com/PollyGlot/google-play-cli/internal/metadata/listing"
)

func TestWriteBody_hostileValuesStillMarshal(t *testing.T) {
	l := listing.NewListing("en-US")
	l.Set(listing.Title, "\xff\xfe\x00<b>& ")
	local := listing.Tree{"en-US": l}
	d := diff.Result{Changes: []diff.Change{{Locale: "en-US", Field: "title", Op: diff.OpUpdate}}}

	body := writeBody(local, "en-US", d)

	var got map[string]string
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("writeBody = %q, not valid JSON: %v", body, err)
	}
	if got["language"] != "en-US" {
		t.Errorf("language = %q, want en-US", got["language"])
	}
	if _, ok := got["title"]; !ok {
		t.Errorf("title missing from %q", body)
	}
}
