package list_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	listcmd "github.com/PollyGlot/google-play-cli/v2/commands/team/grants/list"
	"github.com/PollyGlot/google-play-cli/v2/internal/teamtest"
)

const partialAndCompleteUsers = `{"users":[
  {"email":"alice@example.com","grants":[{"packageName":"com.example.foo","appLevelPermissions":["CAN_REPLY_TO_REVIEWS"]}]},
  {"email":"bob@example.com","partial":true,"grants":[{"packageName":"com.example.foo","appLevelPermissions":["CAN_VIEW_APP_QUALITY"]}]},
  {"email":"owner@example.com","partial":true}
]}`

func TestGrantsList_partialUsers(t *testing.T) {
	for _, tc := range []struct {
		name         string
		body         string
		in           listcmd.Input
		wantPartial  []string
		wantRowMarks map[string]bool
	}{
		{"all", partialAndCompleteUsers, listcmd.Input{}, []string{"bob@example.com", "owner@example.com"}, map[string]bool{"alice@example.com": false, "bob@example.com": true}},
		{"package filter keeps users whose grant on it may be hidden", partialAndCompleteUsers, listcmd.Input{Package: "com.example.bar"}, []string{"bob@example.com", "owner@example.com"}, map[string]bool{}},
		{"user filter on a partial user", partialAndCompleteUsers, listcmd.Input{User: "BOB@example.com"}, []string{"bob@example.com"}, map[string]bool{"bob@example.com": true}},
		{"user filter on a complete user", partialAndCompleteUsers, listcmd.Input{User: "alice@example.com"}, nil, map[string]bool{"alice@example.com": false}},
		{"complete account", twoUsersWithGrants, listcmd.Input{Package: "com.example.foo"}, nil, map[string]bool{"alice@example.com": false, "bob@example.com": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc := teamtest.NewRC(t, teamtest.New(teamtest.UsersList(tc.body)))
			var stderr bytes.Buffer
			rc.Stderr = &stderr

			r, err := listcmd.Run(rc, tc.in)
			if err != nil {
				t.Fatalf("grants list: %v", err)
			}

			note := stderr.String()
			if len(tc.wantPartial) == 0 {
				if note != "" {
					t.Errorf("a complete view must print nothing on stderr; got %q", note)
				}
			} else if !strings.HasPrefix(note, "NOTE: ") || !strings.Contains(note, strings.Join(tc.wantPartial, ", ")) {
				t.Errorf("stderr = %q, want a NOTE naming %v", note, tc.wantPartial)
			}
			if strings.Contains(note, "alice@example.com") {
				t.Errorf("the note names a complete user: %q", note)
			}

			var b bytes.Buffer
			if err := r.Renderers().JSON(&b); err != nil {
				t.Fatalf("JSON render: %v", err)
			}
			var view struct {
				Grants []struct {
					Email   string `json:"email"`
					Partial bool   `json:"partial"`
				} `json:"grants"`
				PartialUsers []string `json:"partialUsers"`
			}
			if err := json.Unmarshal(b.Bytes(), &view); err != nil {
				t.Fatalf("json not parseable: %v\n%s", err, b.String())
			}
			if !reflect.DeepEqual(view.PartialUsers, tc.wantPartial) {
				t.Errorf("partialUsers = %v, want %v", view.PartialUsers, tc.wantPartial)
			}
			marks := map[string]bool{}
			for _, g := range view.Grants {
				marks[g.Email] = g.Partial
			}
			if !reflect.DeepEqual(marks, tc.wantRowMarks) {
				t.Errorf("partial by grant = %v, want %v", marks, tc.wantRowMarks)
			}
			if len(tc.wantPartial) == 0 && strings.Contains(b.String(), "partial") {
				t.Errorf("a complete view must leave the JSON unchanged:\n%s", b.String())
			}
		})
	}
}
