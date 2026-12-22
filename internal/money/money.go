package money

import (
	"fmt"
	"strings"
)

type Money struct {
	CurrencyCode string `json:"currencyCode,omitempty"`
	Units        string `json:"units,omitempty"`
	Nanos        int32  `json:"nanos,omitempty"`
}

func (m Money) Amount() string {
	units := strings.TrimSpace(m.Units)
	if units == "" {
		units = "0"
	}
	if m.Nanos == 0 {
		return units
	}
	nanos := m.Nanos
	sign := ""
	if nanos < 0 {
		nanos = -nanos
		if !strings.HasPrefix(units, "-") {
			sign = "-"
		}
	}
	return sign + units + "." + strings.TrimRight(fmt.Sprintf("%09d", nanos), "0")
}

func Format(m *Money) string {
	if m == nil {
		return ""
	}
	if m.CurrencyCode == "" {
		return m.Amount()
	}
	return m.Amount() + " " + m.CurrencyCode
}
