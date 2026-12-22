package orders_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/orders"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const voidedPage1 = `{
  "pageInfo": {"totalResults": 3, "resultPerPage": 2},
  "tokenPagination": {"nextPageToken": "p2"},
  "voidedPurchases": [
    {"kind": "androidpublisher#voidedPurchase", "orderId": "GPA.0001", "purchaseToken": "tok1", "purchaseTimeMillis": "1700000000000", "voidedTimeMillis": "1700086400000", "voidedSource": 2, "voidedReason": 7},
    {"kind": "androidpublisher#voidedPurchase", "orderId": "GPA.0002", "purchaseTimeMillis": "1700000000000", "voidedTimeMillis": "1700000100000", "voidedSource": 0, "voidedReason": 1, "futureField": {"x": 1}}
  ]
}`

const voidedPage2 = `{
  "voidedPurchases": [
    {"orderId": "GPA.0003", "voidedQuantity": 2, "voidedSource": 1, "voidedReason": 0}
  ]
}`

func listVoided(t *testing.T, fake *testkit.Fake, opts orders.VoidedListOptions) (orders.VoidedList, bool) {
	t.Helper()
	got, truncated, err := orders.ListVoided(context.Background(), &http.Client{Transport: fake}, "com.example.app", opts)
	if err != nil {
		t.Fatalf("ListVoided: %v", err)
	}
	return got, truncated
}

func query(t *testing.T, c testkit.Call) url.Values {
	t.Helper()
	q, err := url.ParseQuery(c.Query)
	if err != nil {
		t.Fatalf("parse query %q: %v", c.Query, err)
	}
	return q
}

func TestListVoided_queryShape(t *testing.T) {
	fake := testkit.NewFake(testkit.Any(http.StatusOK, `{}`))
	start := time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)
	listVoided(t, fake, orders.VoidedListOptions{Start: start, IncludeSubscriptions: true, IncludePartialRefunds: true})

	calls := fake.Calls()
	if len(calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(calls))
	}
	c := calls[0]
	if c.Method != http.MethodGet {
		t.Errorf("method = %q, want GET", c.Method)
	}
	if !strings.HasSuffix(c.Path, "/applications/com.example.app/purchases/voidedpurchases") {
		t.Errorf("path %q is not the voidedpurchases.list endpoint", c.Path)
	}
	q := query(t, c)
	if got := q.Get("startTime"); got != "1788696000000" {
		t.Errorf("startTime = %q, want 1788696000000", got)
	}
	if got := q.Get("type"); got != "1" {
		t.Errorf("type = %q, want 1 (in-app and subscriptions)", got)
	}
	if got := q.Get("includeQuantityBasedPartialRefund"); got != "true" {
		t.Errorf("includeQuantityBasedPartialRefund = %q, want true", got)
	}
	if q.Has("endTime") {
		t.Errorf("endTime must be left to the API default (now): %q", c.Query)
	}
}

func TestListVoided_inappOnly(t *testing.T) {
	fake := testkit.NewFake(testkit.Any(http.StatusOK, `{}`))
	listVoided(t, fake, orders.VoidedListOptions{Start: time.Now().Add(-time.Hour)})
	q := query(t, fake.Calls()[0])
	if got := q.Get("type"); got != "0" {
		t.Errorf("type = %q, want 0 (in-app only)", got)
	}
	if q.Has("includeQuantityBasedPartialRefund") {
		t.Errorf("partial-refund flag sent while off: %v", q)
	}
}

func TestListVoided_followsTokenPagination(t *testing.T) {
	fake := testkit.NewFake(testkit.Sequence(voidedPage1, voidedPage2))
	got, truncated := listVoided(t, fake, orders.VoidedListOptions{Start: time.Now().Add(-time.Hour)})
	if truncated {
		t.Error("an exhausted walk must not report truncation")
	}
	calls := fake.Calls()
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(calls))
	}
	if q := query(t, calls[0]); q.Has("token") {
		t.Errorf("first page must not carry a token: %v", q)
	}
	if got := query(t, calls[1]).Get("token"); got != "p2" {
		t.Errorf("second page token = %q, want p2", got)
	}
	if len(got.Purchases) != 3 || got.Purchases[0].OrderID != "GPA.0001" || got.Purchases[2].OrderID != "GPA.0003" {
		t.Fatalf("purchases = %+v", got.Purchases)
	}
	var env struct {
		VoidedPurchases []json.RawMessage `json:"voidedPurchases"`
	}
	if err := json.Unmarshal(got.Raw, &env); err != nil {
		t.Fatalf("raw envelope: %v (%s)", err, got.Raw)
	}
	if len(env.VoidedPurchases) != 3 {
		t.Fatalf("envelope items = %d, want 3", len(env.VoidedPurchases))
	}
	if !strings.Contains(string(env.VoidedPurchases[1]), `"futureField":{"x":1}`) {
		t.Errorf("item not passed through verbatim: %s", env.VoidedPurchases[1])
	}
}

func TestListVoided_limitCapsAndReportsTruncation(t *testing.T) {
	fake := testkit.NewFake(testkit.Sequence(voidedPage1, voidedPage2))
	got, truncated := listVoided(t, fake, orders.VoidedListOptions{Start: time.Now().Add(-time.Hour), Limit: 2})
	if !truncated {
		t.Error("a limit that hid a page must report truncation")
	}
	if len(fake.Calls()) != 1 {
		t.Errorf("calls = %d, want 1 (the limit is reached on page 1)", len(fake.Calls()))
	}
	if len(got.Purchases) != 2 {
		t.Errorf("purchases = %d, want 2", len(got.Purchases))
	}
}

func TestListVoided_emptyIsEmptyArray(t *testing.T) {
	fake := testkit.NewFake(testkit.Any(http.StatusOK, `{}`))
	got, _ := listVoided(t, fake, orders.VoidedListOptions{Start: time.Now().Add(-time.Hour)})
	if !strings.Contains(string(got.Raw), `"voidedPurchases":[]`) {
		t.Errorf("raw = %s, want an empty voidedPurchases array", got.Raw)
	}
}

func TestListVoided_403_exit11(t *testing.T) {
	fake := testkit.NewFake(testkit.Any(http.StatusForbidden, `{"error":{"message":"The caller does not have permission"}}`))
	_, _, err := orders.ListVoided(context.Background(), &http.Client{Transport: fake}, "com.example.app", orders.VoidedListOptions{Start: time.Now()})
	assertExit(t, err, 11)
}
