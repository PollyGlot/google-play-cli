package money_test

import (
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/money"
)

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   *money.Money
		want string
	}{
		{"absent", nil, ""},
		{"zero units omitted by the API", &money.Money{CurrencyCode: "EUR", Nanos: 990000000}, "0.99 EUR"},
		{"zero units", &money.Money{CurrencyCode: "EUR", Units: "0", Nanos: 50000000}, "0.05 EUR"},
		{"zero amount", &money.Money{CurrencyCode: "EUR"}, "0 EUR"},
		{"three-decimal currency", &money.Money{CurrencyCode: "KWD", Units: "1", Nanos: 235000000}, "1.235 KWD"},
		{"zero-decimal currency", &money.Money{CurrencyCode: "JPY", Units: "150"}, "150 JPY"},
		{"negative", &money.Money{CurrencyCode: "USD", Units: "-1", Nanos: -750000000}, "-1.75 USD"},
		{"negative with zero units", &money.Money{CurrencyCode: "USD", Units: "0", Nanos: -750000000}, "-0.75 USD"},
		{"negative with units omitted", &money.Money{CurrencyCode: "USD", Nanos: -750000000}, "-0.75 USD"},
		{"smallest fraction", &money.Money{CurrencyCode: "USD", Units: "1", Nanos: 1}, "1.000000001 USD"},
		{"no currency", &money.Money{Units: "2", Nanos: 500000000}, "2.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := money.Format(tc.in); got != tc.want {
				t.Errorf("Format(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
