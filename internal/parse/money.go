package parse

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var errMoney = errors.New("money")

type Sum struct {
	Minor    int64
	Currency string
}

func ParseDisplay(raw string) (Sum, error) {
	number, currency, ok := splitCurrency(raw)
	if !ok {
		return Sum{}, fmt.Errorf("%w: currency", errMoney)
	}
	number, sep := displaySep(stripGroups(number))
	minor, err := minorParts(number, sep)
	if err != nil {
		return Sum{}, err
	}
	return Sum{Minor: minor, Currency: currency}, nil
}

func ParseMajor(raw, currency string) (Sum, error) {
	if currency == "" {
		return Sum{}, fmt.Errorf("%w: currency", errMoney)
	}
	minor, err := majorMinor(strings.TrimSpace(raw))
	if err != nil {
		return Sum{}, err
	}
	return Sum{Minor: minor, Currency: currency}, nil
}

func majorMinor(s string) (int64, error) {
	if s == "" || strings.Contains(s, ",") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, fmt.Errorf("%w: digits", errMoney)
	}
	whole := s
	frac := ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		if strings.IndexByte(s[i+1:], '.') >= 0 {
			return 0, fmt.Errorf("%w: separator", errMoney)
		}
		whole = s[:i]
		frac = s[i+1:]
		if frac == "" || !digits(frac) {
			return 0, fmt.Errorf("%w: fraction", errMoney)
		}
	}
	if whole == "" {
		whole = "0"
	}
	if !digits(whole) || whole == "" {
		return 0, fmt.Errorf("%w: digits", errMoney)
	}
	roundUp := false
	if len(frac) > 2 {
		if frac[2] >= '5' {
			roundUp = true
		}
		frac = frac[:2]
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	if roundUp {
		f++
		if f == 100 {
			f = 0
			if w == math.MaxInt64 {
				return 0, fmt.Errorf("%w: size", errMoney)
			}
			w++
		}
	}
	if w > (math.MaxInt64-f)/100 {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	return w*100 + f, nil
}

func ParseDecimal(raw, currency string) (Sum, error) {
	if currency == "" {
		return Sum{}, fmt.Errorf("%w: currency", errMoney)
	}
	minor, err := minorParts(strings.TrimSpace(raw), '.')
	if err != nil {
		return Sum{}, err
	}
	return Sum{Minor: minor, Currency: currency}, nil
}

func splitCurrency(raw string) (string, string, bool) {
	s := strings.TrimSpace(raw)
	switch {
	case strings.HasSuffix(s, "₽"):
		return strings.TrimSpace(strings.TrimSuffix(s, "₽")), "RUB", true
	case strings.HasSuffix(s, "$"):
		return strings.TrimSpace(strings.TrimSuffix(s, "$")), "USD", true
	case strings.HasSuffix(s, "€"):
		return strings.TrimSpace(strings.TrimSuffix(s, "€")), "EUR", true
	default:
		return "", "", false
	}
}

func displaySep(s string) (string, byte) {
	dot := strings.LastIndexByte(s, '.')
	comma := strings.LastIndexByte(s, ',')
	switch {
	case dot >= 0 && comma >= 0 && dot > comma:
		return strings.ReplaceAll(s, ",", ""), '.'
	case dot >= 0 && comma >= 0:
		return strings.ReplaceAll(s, ".", ""), ','
	case dot >= 0:
		return s, '.'
	default:
		return s, ','
	}
}

func stripGroups(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '\u00a0', '\u202f':
			return -1
		default:
			return r
		}
	}, s)
}

func minorParts(s string, sep byte) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("%w: empty", errMoney)
	}
	whole := s
	frac := ""
	if i := strings.IndexByte(s, sep); i >= 0 {
		if strings.IndexByte(s[i+1:], sep) >= 0 {
			return 0, fmt.Errorf("%w: separator", errMoney)
		}
		whole = s[:i]
		frac = s[i+1:]
		if frac == "" {
			return 0, fmt.Errorf("%w: fraction", errMoney)
		}
	}
	if whole == "" || !digits(whole) || !digits(frac) {
		return 0, fmt.Errorf("%w: digits", errMoney)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%w: scale", errMoney)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	if w > (math.MaxInt64-f)/100 {
		return 0, fmt.Errorf("%w: size", errMoney)
	}
	return w*100 + f, nil
}

func digits(s string) bool {
	if s == "" {
		return true
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
