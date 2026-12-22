package add_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	addcmd "github.com/PollyGlot/google-play-cli/v2/commands/team/users/add"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/teamtest"
)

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

func preview(t *testing.T, rc *kernel.RunContext, in addcmd.Input) (map[string]any, error) {
	t.Helper()
	r, err := addcmd.Run(rc, in)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := r.Renderers().JSON(&b); err != nil {
		t.Fatalf("JSON render: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b.Bytes(), &m); err != nil {
		t.Fatalf("dry-run JSON not parseable: %v\n%s", err, b.String())
	}
	return m, nil
}

func TestAdd_dryRun_role_matchesInput(t *testing.T) {
	rt := teamtest.New()
	rc := teamtest.NewRC(t, rt)

	m, err := preview(t, rc, addcmd.Input{Email: "bob@example.com", Role: "reviewer", RoleSet: true, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if m["dryRun"] != true {
		t.Errorf("dryRun = %v, want true", m["dryRun"])
	}
	perms := toStrings(m["permissions"])
	want := []string{"CAN_VIEW_NON_FINANCIAL_DATA_GLOBAL", "CAN_VIEW_APP_QUALITY_GLOBAL", "CAN_REPLY_TO_REVIEWS_GLOBAL"}
	if strings.Join(perms, ",") != strings.Join(want, ",") {
		t.Errorf("permissions = %v, want %v", perms, want)
	}
	if reqs := toStrings(m["requires"]); len(reqs) != 0 {
		t.Errorf("routine add requires = %v, want none", reqs)
	}
	if rt.Wrote() {
		t.Errorf("dry-run must make no write; calls=%v", rt.Calls())
	}
}

func TestAdd_dryRun_admin_requiresGrantAdmin(t *testing.T) {
	rt := teamtest.New()
	rc := teamtest.NewRC(t, rt)

	m, err := preview(t, rc, addcmd.Input{Email: "ada@example.com", Role: "admin", RoleSet: true, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run must preview even without --grant-admin: %v", err)
	}
	if got := toStrings(m["requires"]); strings.Join(got, ",") != "grant-admin" {
		t.Errorf("requires = %v, want [grant-admin]", got)
	}
}

func TestAdd_live_routine_creates(t *testing.T) {
	rt := teamtest.New(teamtest.Fail("POST", "/users", 200, `{"email":"bob@example.com"}`))
	rc := teamtest.NewRC(t, rt)

	_, err := addcmd.Run(rc, addcmd.Input{Email: "bob@example.com", Permissions: []string{"reply-reviews"}, PermsSet: true})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	calls := rt.Calls()
	if len(calls) != 1 || calls[0].Method != "POST" || !strings.HasSuffix(calls[0].Path, "/users") {
		t.Fatalf("expected one POST .../users; calls=%v", calls)
	}
	if !strings.Contains(string(calls[0].Body), "CAN_REPLY_TO_REVIEWS_GLOBAL") {
		t.Errorf("create body should carry the resolved account enum; body=%s", calls[0].Body)
	}
}

func TestAdd_admin_withoutGrantAdmin_exit3(t *testing.T) {
	t.Setenv("CI", "true")
	rt := teamtest.New(teamtest.Fail("POST", "/users", 200, `{}`))
	rc := teamtest.NewRC(t, rt)

	_, err := addcmd.Run(rc, addcmd.Input{Email: "ada@example.com", Role: "admin", RoleSet: true})
	if got := exitCodeOf(t, err); got != 3 {
		t.Fatalf("exit = %d, want 3; err=%v", got, err)
	}
	if !strings.Contains(err.Error(), "grant-admin") {
		t.Errorf("refusal %q should name --grant-admin", err.Error())
	}
	if rt.Wrote() {
		t.Errorf("a refused admin add must not write; calls=%v", rt.Calls())
	}
	var sfe *exit.SafetyFlagError
	if !errors.As(err, &sfe) || sfe.Flag != "grant-admin" {
		t.Errorf("err should be a *exit.SafetyFlagError{Flag:\"grant-admin\"}, got %v", err)
	}
}

func TestAdd_admin_withGrantAdmin_dryRun_previewsOnly(t *testing.T) {
	rt := teamtest.New()
	rc := teamtest.NewRC(t, rt)

	_, err := addcmd.Run(rc, addcmd.Input{Email: "ada@example.com", Role: "admin", RoleSet: true, GrantAdmin: true, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if rt.Wrote() {
		t.Errorf("dry-run must make no write; calls=%v", rt.Calls())
	}
}

func TestAdd_flagMisuse_exit2(t *testing.T) {
	rt := teamtest.New()
	rc := teamtest.NewRC(t, rt)

	if _, err := addcmd.Run(rc, addcmd.Input{Email: "x@example.com", Role: "viewer", RoleSet: true, Permissions: []string{"reply-reviews"}, PermsSet: true}); exitCodeOf(t, err) != 2 {
		t.Errorf("--role AND --permissions should be exit 2")
	}
	if _, err := addcmd.Run(rc, addcmd.Input{Email: "x@example.com"}); exitCodeOf(t, err) != 2 {
		t.Errorf("bare add (no role/permissions) should be exit 2")
	}
	if rt.Wrote() {
		t.Errorf("misuse must make no write; calls=%v", rt.Calls())
	}
}

func TestAdd_forbidden_exit11(t *testing.T) {
	rt := teamtest.New(teamtest.Fail("POST", "/users", 403, `{"error":{"message":"nope"}}`))
	rc := teamtest.NewRC(t, rt)

	_, err := addcmd.Run(rc, addcmd.Input{Email: "bob@example.com", Role: "viewer", RoleSet: true})
	if got := exitCodeOf(t, err); got != 11 {
		t.Errorf("exit = %d, want 11; err=%v", got, err)
	}
	if !strings.Contains(err.Error(), "Users & permissions") {
		t.Errorf("403 hint should point at Users & permissions; got %q", err.Error())
	}
}

func TestNewCommand_flags(t *testing.T) {
	cmd := addcmd.NewCommand(kernel.Boot{})
	for _, name := range []string{"role", "permissions", "grant-admin", "dry-run", "developer-id", "output"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing --%s flag", name)
		}
	}
}

func toStrings(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestAdd_blankSelector_exit2(t *testing.T) {
	cases := map[string]addcmd.Input{
		`--permissions ""`:       {Permissions: []string{}, PermsSet: true},
		`--permissions " , "`:    {Permissions: []string{" ", " "}, PermsSet: true},
		`--permissions "\u00a0"`: {Permissions: []string{"\u00a0"}, PermsSet: true},
		`--role ""`:              {Role: "", RoleSet: true},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			rt := teamtest.New()
			rc := teamtest.NewRC(t, rt)
			in.Email = "bob@example.com"
			in.DryRun = true
			_, err := addcmd.Run(rc, in)
			if got := exitCodeOf(t, err); got != 2 {
				t.Fatalf("exit = %d, want 2; err=%v", got, err)
			}
			if strings.Contains(err.Error(), "--clear") {
				t.Errorf("add has no --clear; message must not mention it; got %q", err.Error())
			}
			if calls := rt.Calls(); len(calls) != 0 {
				t.Errorf("a blank selector must reach no HTTP; calls=%v", calls)
			}
		})
	}
}

func TestAdd_empty2xxBody_exit30(t *testing.T) {
	rt := teamtest.New(teamtest.Fail("POST", "/users", 200, ""))
	rc := teamtest.NewRC(t, rt)

	_, err := addcmd.Run(rc, addcmd.Input{Email: "bob@example.com", Permissions: []string{"reply-reviews"}, PermsSet: true})
	if got := exitCodeOf(t, err); got != 30 {
		t.Errorf("exit = %d, want 30 (undecodable 2xx body); err=%v", got, err)
	}
	if !rt.Wrote() {
		t.Errorf("the exit must come from the users.create answer; calls=%v", rt.Calls())
	}
}
