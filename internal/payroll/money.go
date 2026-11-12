package payroll

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// All monetary amounts in the application are stored as int64 US cents to
// avoid binary floating point drift. Rates are stored in basis points
// (1 bp = 0.01%), so 15% is 1500.

var ErrInvalidAmount = errors.New("invalid amount")

// FormatUSD renders cents as "$1,234.56".
func FormatUSD(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	s := fmt.Sprintf("$%s.%02d", groupThousands(cents/100), cents%100)
	if neg {
		return "-" + s
	}
	return s
}

// FormatDecimal renders cents as a plain decimal string ("1234.56"), suitable
// for form inputs and CSV files.
func FormatDecimal(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	s := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	if neg {
		return "-" + s
	}
	return s
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// ParseDecimal parses a user supplied amount such as "1,250.5" or "$90000"
// into hundredths (cents for money, basis points for percentages).
// At most two decimal places are accepted.
func ParseDecimal(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ErrInvalidAmount
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if hasFrac && (len(frac) == 0 || len(frac) > 2) {
		return 0, ErrInvalidAmount
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, ErrInvalidAmount
		}
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	var f int64
	if frac != "" {
		if len(frac) == 1 {
			frac += "0"
		}
		f, _ = strconv.ParseInt(frac, 10, 64)
	}
	v := w*100 + f
	if neg {
		v = -v
	}
	return v, nil
}

// FormatPercent renders basis points as a percentage string, e.g. 1500 -> "15".
func FormatPercent(bp int64) string {
	if bp%100 == 0 {
		return strconv.FormatInt(bp/100, 10)
	}
	return strings.TrimRight(FormatDecimal(bp), "0")
}

// divRound divides num by den rounding half away from zero (half-up for the
// positive amounts payroll deals with).
func divRound(num, den int64) int64 {
	if num < 0 {
		return -divRound(-num, den)
	}
	return (num + den/2) / den
}

// PercentOf applies a basis point rate to an amount in cents.
func PercentOf(cents, bp int64) int64 {
	return divRound(cents*bp, 10000)
}
