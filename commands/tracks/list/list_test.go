package list_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/commands/tracks/list"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func rowByTrack(rows []list.TrackRow) map[string]list.TrackRow {
	m := make(map[string]list.TrackRow, len(rows))
	for _, r := range rows {
		m[r.Track] = r
	}
	return m
}

type listAPI struct {
	editID     string
	tracksResp string
	insertCode int
	tracksCode int
	insertBody string

	fake *testkit.Fake
}

func (a *listAPI) serve(t *testing.T) *testkit.Fake {
	t.Helper()
	a.fake = testkit.NewFake(func(c testkit.Call) (int, string, bool) {
		switch {
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			body := a.insertBody
			if body == "" {
				body = fmt.Sprintf(`{"id":%q,"expiryTimeSeconds":"1700000000"}`, a.editID)
			}
			return a.insertCode, body, true
		case c.Method == http.MethodDelete && strings.Contains(c.Path, "/edits/"):
			return 204, "", true
		case c.Method == http.MethodGet && strings.HasSuffix(c.Path, "/tracks"):
			return a.tracksCode, a.tracksResp, true
		}
		return 0, "", false
	}, testkit.Refuse(t, " (read-only list must not write/commit)"))
	return a.fake
}

func (a *listAPI) calls() []string {
	var out []string
	for range a.fake.TokenExchanges() {
		out = append(out, "POST /token")
	}
	for _, c := range a.fake.Calls() {
		out = append(out, c.Method+" "+c.Path)
	}
	return out
}

func newRC(t *testing.T, rt http.RoundTripper) (*kernel.RunContext, *bytes.Buffer) {
	t.Helper()
	sa, err := serviceaccount.Parse(testkit.ServiceAccountJSON(t))
	if err != nil {
		t.Fatalf("serviceaccount.Parse: %v", err)
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: rt})
	var stdout bytes.Buffer
	boot := kernel.Boot{Stdout: &stdout}
	rc := kernel.NewForTest(ctx, boot, kernel.Inputs{Format: output.FormatJSON})
	rc.Account = sa
	return rc, &stdout
}

func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var coder interface{ ExitCode() int }
	if !errors.As(err, &coder) {
		t.Fatalf("err = %v (%T), want one implementing ExitCode()", err, err)
	}
	return coder.ExitCode()
}

func TestRun_listsEveryTrack_happyPath(t *testing.T) {
	raw := `{"tracks":[` +
		`{"track":"production","releases":[{"name":"142","status":"completed","versionCodes":["142"],"userFraction":1.0}]},` +
		`{"track":"qa-closed","releases":[{"name":"99","status":"completed","versionCodes":["99"]}]}` +
		`]}`
	api := &listAPI{editID: "edit-list", tracksResp: raw}
	rc, _ := newRC(t, api.serve(t))

	r, err := list.Run(rc, list.Input{Package: "com.example.app"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if r == nil {
		t.Fatal("Run returned nil Renderable on happy path")
	}

	if api.fake.TokenExchanges() == 0 {
		t.Errorf("the fake saw no /token exchange; calls=%v", api.calls())
	}
	wantSequence := []string{
		"POST /token",
		"POST /androidpublisher/v3/applications/com.example.app/edits",
		"GET /androidpublisher/v3/applications/com.example.app/edits/edit-list/tracks",
		"DELETE /androidpublisher/v3/applications/com.example.app/edits/edit-list",
	}
	if len(api.calls()) != len(wantSequence) {
		t.Fatalf("got %d calls (%v), want %d", len(api.calls()), api.calls(), len(wantSequence))
	}
	for i, want := range wantSequence {
		if api.calls()[i] != want {
			t.Errorf("call %d = %q, want %q", i, api.calls()[i], want)
		}
	}

	var jsonOut bytes.Buffer
	if err := r.Renderers().JSON(&jsonOut); err != nil {
		t.Fatalf("JSON render: %v", err)
	}
	if got := strings.TrimSpace(jsonOut.String()); got != strings.TrimSpace(raw) {
		t.Errorf("JSON output = %s\nwant raw edits.tracks.list payload = %s", got, raw)
	}
}

func TestBuildRows_injectsAbsentStandardTracks_andMarksKind(t *testing.T) {
	api := []tracks.Track{
		{Track: "production", Releases: []tracks.Release{{Name: "142", Status: "completed", VersionCodes: []string{"142"}, UserFraction: 1.0}}},
		{Track: "qa-closed", Releases: []tracks.Release{{Name: "99", Status: "completed", VersionCodes: []string{"99"}}}},
	}
	rows := list.BuildRows(api)

	by := rowByTrack(rows)
	for _, std := range []string{"internal", "alpha", "beta", "production"} {
		r, ok := by[std]
		if !ok {
			t.Errorf("standard track %q missing from rows", std)
			continue
		}
		if r.Kind != "standard" {
			t.Errorf("track %q kind = %q, want standard", std, r.Kind)
		}
	}
	if r, ok := by["qa-closed"]; !ok || r.Kind != "custom" {
		t.Errorf("custom track qa-closed = %+v (present=%v), want kind=custom", r, ok)
	}

	wantOrder := []string{"internal", "alpha", "beta", "production", "qa-closed"}
	if len(rows) != len(wantOrder) {
		t.Fatalf("got %d rows (%v), want %d", len(rows), trackNames(rows), len(wantOrder))
	}
	for i, want := range wantOrder {
		if rows[i].Track != want {
			t.Errorf("row %d = %q, want %q (order: %v)", i, rows[i].Track, want, trackNames(rows))
		}
	}
}

func trackNames(rows []list.TrackRow) []string {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Track
	}
	return names
}

func TestBuildRows_topRelease_isHighestVersionCode(t *testing.T) {
	api := []tracks.Track{
		{Track: "production", Releases: []tracks.Release{
			{Name: "142", Status: "completed", VersionCodes: []string{"142"}, UserFraction: 1.0},
			{Name: "143", Status: "inProgress", VersionCodes: []string{"143"}, UserFraction: 0.1},
			{Name: "150-draft", Status: "draft", VersionCodes: []string{"150"}},
		}},
	}
	row := rowByTrack(list.BuildRows(api))["production"]

	if !row.HasRelease {
		t.Fatal("production row HasRelease = false, want true")
	}
	if row.Release != "150-draft" {
		t.Errorf("top release name = %q, want 150-draft (highest version code)", row.Release)
	}
	if row.Status != "draft" {
		t.Errorf("top release status = %q, want draft", row.Status)
	}
	if strings.Join(row.VersionCodes, ",") != "150" {
		t.Errorf("top release versionCodes = %v, want [150]", row.VersionCodes)
	}
}

func TestBuildRows_topRelease_comparesMaxVersionCodePerRelease(t *testing.T) {
	api := []tracks.Track{
		{Track: "beta", Releases: []tracks.Release{
			{Name: "single", Status: "completed", VersionCodes: []string{"150"}},
			{Name: "multi", Status: "inProgress", VersionCodes: []string{"200", "201"}, UserFraction: 0.2},
		}},
	}
	row := rowByTrack(list.BuildRows(api))["beta"]
	if row.Release != "multi" {
		t.Errorf("top release = %q, want multi (max code 201 > 150)", row.Release)
	}
}

func TestBuildRows_neverUsedStandardTrack_hasNoRelease(t *testing.T) {
	row := rowByTrack(list.BuildRows(nil))["alpha"]
	if row.Track != "alpha" {
		t.Fatalf("alpha row missing: %+v", row)
	}
	if row.HasRelease {
		t.Errorf("never-used alpha HasRelease = true, want false")
	}
	if row.Release != "" || row.Status != "" || len(row.VersionCodes) != 0 {
		t.Errorf("never-used alpha row = %+v, want empty release fields", row)
	}
}

func TestDefaultColumns_documentedOrder(t *testing.T) {
	want := []string{"track", "kind", "release", "status", "userFraction", "versionCodes"}
	cols, err := list.ResolveColumns("")
	if err != nil {
		t.Fatalf("ResolveColumns(\"\"): %v", err)
	}
	got := make([]string, len(cols))
	for i, c := range cols {
		got[i] = c.Key
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("default columns = %v, want %v", got, want)
	}
}

func TestRenderTable_defaultColumns_summarizesEveryTrack(t *testing.T) {
	api := []tracks.Track{
		{Track: "production", Releases: []tracks.Release{{Name: "143", Status: "inProgress", VersionCodes: []string{"143"}, UserFraction: 0.1}}},
		{Track: "beta", Releases: []tracks.Release{{Name: "140", Status: "completed", VersionCodes: []string{"140"}, UserFraction: 1.0}}},
		{Track: "qa-closed", Releases: []tracks.Release{{Name: "99", Status: "draft", VersionCodes: []string{"99"}}}},
	}
	defCols, _ := list.ResolveColumns("")
	p := list.Payload{Rows: list.BuildRows(api), Columns: defCols}

	var buf bytes.Buffer
	if err := p.Renderers().Table(&buf); err != nil {
		t.Fatalf("Table render: %v", err)
	}
	out := buf.String()

	for _, want := range []string{"TRACK", "KIND", "RELEASE", "STATUS", "USER_FRACTION", "VERSION_CODES"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing header %q:\n%s", want, out)
		}
	}
	for _, want := range []string{"internal", "alpha", "beta", "production", "qa-closed", "standard", "custom"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "10%") {
		t.Errorf("table missing inProgress userFraction 10%%:\n%s", out)
	}
	if strings.Contains(out, "100%") {
		t.Errorf("table shows a percent for a completed release (should be blank):\n%s", out)
	}
}

func TestRenderMarkdown_isGFMTable_respectsColumnsOverride(t *testing.T) {
	api := []tracks.Track{
		{Track: "production", Releases: []tracks.Release{{Name: "143", Status: "inProgress", VersionCodes: []string{"143"}, UserFraction: 0.1}}},
	}
	cols, _ := list.ResolveColumns("track,kind")
	p := list.Payload{Rows: list.BuildRows(api), Columns: cols}

	var buf bytes.Buffer
	if err := p.Renderers().Markdown(&buf); err != nil {
		t.Fatalf("Markdown render: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "---") {
		t.Errorf("markdown output = %q, want a GFM `---` separator row", out)
	}
	if !strings.Contains(out, "production") || !strings.Contains(strings.ToUpper(out), "TRACK") {
		t.Errorf("markdown output = %q, want track column", out)
	}
	if strings.Contains(strings.ToLower(out), "version") || strings.Contains(strings.ToLower(out), "status") {
		t.Errorf("markdown output = %q, want only track,kind columns under override", out)
	}
}

func TestRun_unknownColumn_exit2(t *testing.T) {
	api := &listAPI{}
	rc, _ := newRC(t, api.serve(t))
	_, err := list.Run(rc, list.Input{Package: "com.example.app", Columns: "track,bogus"})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
	if len(api.calls()) != 0 {
		t.Errorf("expected zero HTTP calls before usage error, saw: %v", api.calls())
	}
}

func TestRun_unknownPackage_exit30WithHint(t *testing.T) {
	api := &listAPI{
		insertCode: 404,
		insertBody: `{"error":{"code":404,"message":"Application not found.","errors":[{"reason":"applicationNotFound"}]}}`,
	}
	rc, _ := newRC(t, api.serve(t))

	_, err := list.Run(rc, list.Input{Package: "com.example.unknown"})
	if code := exitCodeOf(t, err); code != 30 {
		t.Errorf("ExitCode() = %d, want 30", code)
	}
	if !strings.Contains(err.Error(), "apps list") {
		t.Errorf("error %q, want a hint mentioning `gplay apps list`", err.Error())
	}
	for _, c := range api.calls() {
		if strings.HasPrefix(c, "DELETE ") {
			t.Errorf("unexpected DELETE after failed insert; calls = %v", api.calls())
		}
	}
}

func TestRun_forbidden_exit11WithHint(t *testing.T) {
	api := &listAPI{
		insertCode: 403,
		insertBody: `{"error":{"code":403,"message":"The caller does not have permission"}}`,
	}
	rc, _ := newRC(t, api.serve(t))

	_, err := list.Run(rc, list.Input{Package: "com.example.app"})
	if code := exitCodeOf(t, err); code != 11 {
		t.Errorf("ExitCode() = %d, want 11", code)
	}
	if !strings.Contains(err.Error(), "Users and permissions") {
		t.Errorf("error %q, want a grant-access hint mentioning Play Console → Users and permissions", err.Error())
	}
}

func TestRun_tracksListError_discardsEditAndPropagates(t *testing.T) {
	api := &listAPI{
		editID:     "edit-err",
		tracksCode: 503,
		tracksResp: `{"error":{"code":503,"message":"Backend error"}}`,
	}
	rc, _ := newRC(t, api.serve(t))

	_, err := list.Run(rc, list.Input{Package: "com.example.app"})
	if code := exitCodeOf(t, err); code != 40 {
		t.Errorf("ExitCode() = %d, want 40", code)
	}
	sawDelete := false
	for _, c := range api.calls() {
		if strings.HasPrefix(c, "DELETE ") && strings.Contains(c, "/edits/edit-err") {
			sawDelete = true
		}
	}
	if !sawDelete {
		t.Errorf("Edit not discarded after a failed listing; calls = %v", api.calls())
	}
}

func TestRun_noAccount_exit10(t *testing.T) {
	api := &listAPI{}
	rc, _ := newRC(t, api.serve(t))
	rc.Account = nil
	_, err := list.Run(rc, list.Input{Package: "com.example.app"})
	if code := exitCodeOf(t, err); code != 10 {
		t.Errorf("ExitCode() = %d, want 10", code)
	}
	if len(api.calls()) != 0 {
		t.Errorf("expected zero HTTP calls before auth error, saw: %v", api.calls())
	}
}

func TestRun_missingPackage_exit2(t *testing.T) {
	api := &listAPI{}
	rc, _ := newRC(t, api.serve(t))
	_, err := list.Run(rc, list.Input{})
	if code := exitCodeOf(t, err); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
	if len(api.calls()) != 0 {
		t.Errorf("expected zero HTTP calls before usage error, saw: %v", api.calls())
	}
}
