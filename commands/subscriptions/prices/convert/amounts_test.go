package convert_test

import (
	"net/http"
	"strings"
	"testing"

	convertcmd "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/prices/convert"
	"github.com/PollyGlot/google-play-cli/v2/internal/output/outputtest"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

const amountsBody = `{"convertedRegionPrices":{` +
	`"DE":{"regionCode":"DE","price":{"currencyCode":"EUR","nanos":990000000}},` +
	`"FR":{"regionCode":"FR","price":{"currencyCode":"EUR","units":"4","nanos":500000000}},` +
	`"JP":{"regionCode":"JP","price":{"currencyCode":"JPY","units":"150"}},` +
	`"KW":{"regionCode":"KW","price":{"currencyCode":"KWD","units":"1","nanos":235000000}},` +
	`"US":{"regionCode":"US","price":{"currencyCode":"USD","units":"-1","nanos":-750000000}},` +
	`"XX":{"regionCode":"XX"}}}`

func TestRun_humanViews_showExactAmounts(t *testing.T) {
	r, err := convertcmd.Run(newRC(t, testkit.NewFake(testkit.Any(http.StatusOK, amountsBody))), convertcmd.Input{Package: "com.example.app", Price: "0.99", Currency: "EUR"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	human := outputtest.RenderHuman(t, r)
	wantTable := "DE\t0.99 EUR\nFR\t4.5 EUR\nJP\t150 JPY\nKW\t1.235 KWD\nUS\t-1.75 USD\nXX\t\n"
	if got := human["table"]; got != wantTable {
		t.Errorf("table = %q, want %q", got, wantTable)
	}
	for _, row := range []string{"| DE | 0.99 | EUR |", "| JP | 150 | JPY |", "| KW | 1.235 | KWD |", "| US | -1.75 | USD |"} {
		if !strings.Contains(human["markdown"], row) {
			t.Errorf("markdown lacks %q:\n%s", row, human["markdown"])
		}
	}
	if got := strings.TrimSpace(string(outputtest.RenderJSON(t, r))); got != amountsBody {
		t.Errorf("json = %s, want the API bytes verbatim", got)
	}
}
