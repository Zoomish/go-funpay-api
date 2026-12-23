package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"

	htmlparser "golang.org/x/net/html"
)

type CurrencyRate struct {
	From string
	To   string
	Rate string
}

func ParseCurrencyRate(body []byte) (CurrencyRate, error) {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' || !json.Valid(trim) {
		return CurrencyRate{}, fmt.Errorf("%w: json", errPage)
	}
	var doc struct {
		Modal string `json:"modal"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil {
		return CurrencyRate{}, fmt.Errorf("%w: json", errPage)
	}
	if strings.TrimSpace(doc.Modal) == "" {
		return CurrencyRate{}, fmt.Errorf("%w: modal", errPage)
	}
	text := modalText(doc.Modal)
	rate, to, rest, ok := rateAndTo(text)
	if !ok {
		return CurrencyRate{}, fmt.Errorf("%w: rate", errPage)
	}
	from, ok := firstCurrency(rest)
	if !ok || from == to {
		return CurrencyRate{}, fmt.Errorf("%w: currency", errPage)
	}
	return CurrencyRate{From: from, To: to, Rate: rate}, nil
}

func ParseCabinetCurrency(body []byte) (string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	seen := map[string]bool{}
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return "", fmt.Errorf("%w: html", errPage)
			}
			var missing []string
			for _, cy := range []string{"RUB", "USD", "EUR"} {
				if !seen[cy] {
					missing = append(missing, cy)
				}
			}
			if len(missing) != 1 {
				return "", fmt.Errorf("%w: currency", errPage)
			}
			return missing[0], nil
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if string(name) != "a" {
				continue
			}
			attrs := tagAttrs(z, hasAttr)
			if !hasClass(attrs["class"], "user-cy-switcher") {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(attrs["data-cy"])) {
			case "rub":
				seen["RUB"] = true
			case "usd":
				seen["USD"] = true
			case "eur":
				seen["EUR"] = true
			}
		}
	}
}

func RateFromCalc(methods []CalcMethod, from, to string) (string, error) {
	if from == "" || to == "" || from == to {
		return "", fmt.Errorf("%w: currency", errPage)
	}
	prices := map[string]map[string]*big.Rat{}
	for _, method := range methods {
		if !cardMethod(method.Name) {
			continue
		}
		cy, ok := unitCurrency(method.Unit)
		if !ok {
			continue
		}
		amount, ok := parseRateDecimal(method.Price)
		if !ok {
			continue
		}
		if prices[method.Name] == nil {
			prices[method.Name] = map[string]*big.Rat{}
		}
		prices[method.Name][cy] = amount
	}
	for _, pair := range prices {
		fromPrice, fromOK := pair[from]
		toPrice, toOK := pair[to]
		if !fromOK || !toOK {
			continue
		}
		rate := new(big.Rat).Quo(toPrice, fromPrice)
		if rate.Sign() <= 0 {
			return "", fmt.Errorf("%w: rate", errPage)
		}
		return formatRate(rate), nil
	}
	return "", fmt.Errorf("%w: methods", errPage)
}

func cardMethod(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "карт") || strings.Contains(lower, "card")
}

func unitCurrency(unit string) (string, bool) {
	switch strings.TrimSpace(unit) {
	case "₽":
		return "RUB", true
	case "$":
		return "USD", true
	case "€":
		return "EUR", true
	default:
		return "", false
	}
}

func parseRateDecimal(raw string) (*big.Rat, bool) {
	s := stripGroups(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, ",", ".")
	if s == "" {
		return nil, false
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok || r.Sign() <= 0 {
		return nil, false
	}
	return r, true
}

func formatRate(r *big.Rat) string {
	s := r.FloatString(12)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func modalText(modal string) string {
	unescaped := html.UnescapeString(modal)
	var b strings.Builder
	inTag := false
	for _, r := range unescaped {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteByte(' ')
		case inTag:
		case r == '\u00a0' || r == '\u202f' || unicode.IsSpace(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func rateAndTo(text string) (rate, to, rest string, ok bool) {
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			continue
		}
		if i > 0 && continuedNumber(text[i-1]) {
			continue
		}
		j := i
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j < len(text) && (text[j] == '.' || text[j] == ',') {
			k := j + 1
			if k >= len(text) || text[k] < '0' || text[k] > '9' {
				i = j - 1
				continue
			}
			j = k + 1
			for j < len(text) && text[j] >= '0' && text[j] <= '9' {
				j++
			}
		}
		p := j
		for p < len(text) && text[p] == ' ' {
			p++
		}
		code, n := currencyAt(text, p)
		if n == 0 {
			i = j - 1
			continue
		}
		return strings.ReplaceAll(text[i:j], ",", "."), code, text[p+n:], true
	}
	return "", "", "", false
}

func continuedNumber(b byte) bool {
	return b >= '0' && b <= '9' || b == '.' || b == ','
}

func firstCurrency(text string) (string, bool) {
	for i := 0; i < len(text); {
		if code, n := currencyAt(text, i); n > 0 {
			return code, true
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		i += size
	}
	return "", false
}

func currencyAt(text string, i int) (string, int) {
	if i < 0 || i >= len(text) {
		return "", 0
	}
	switch {
	case strings.HasPrefix(text[i:], "₽"):
		return "RUB", len("₽")
	case strings.HasPrefix(text[i:], "$"):
		return "USD", 1
	case strings.HasPrefix(text[i:], "€"):
		return "EUR", len("€")
	default:
		return "", 0
	}
}
