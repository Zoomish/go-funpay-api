package parse

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	htmlparser "golang.org/x/net/html"
)

var errBalance = errors.New("balance")

type CurrencySum struct {
	Total     Sum
	Available Sum
}

type OfferBalance struct {
	RUB CurrencySum
	USD CurrencySum
	EUR CurrencySum
}

func ParseOfferBalance(body []byte) (OfferBalance, error) {
	attrs, err := methodSelect(body)
	if err != nil {
		return OfferBalance{}, err
	}
	var out OfferBalance
	out.RUB.Total, err = decimalAttr(attrs, "data-balance-total-rub", "RUB")
	if err != nil {
		return OfferBalance{}, err
	}
	out.RUB.Available, err = decimalAttr(attrs, "data-balance-rub", "RUB")
	if err != nil {
		return OfferBalance{}, err
	}
	out.USD.Total, err = decimalAttr(attrs, "data-balance-total-usd", "USD")
	if err != nil {
		return OfferBalance{}, err
	}
	out.USD.Available, err = decimalAttr(attrs, "data-balance-usd", "USD")
	if err != nil {
		return OfferBalance{}, err
	}
	out.EUR.Total, err = decimalAttr(attrs, "data-balance-total-eur", "EUR")
	if err != nil {
		return OfferBalance{}, err
	}
	out.EUR.Available, err = decimalAttr(attrs, "data-balance-eur", "EUR")
	if err != nil {
		return OfferBalance{}, err
	}
	return out, nil
}

func decimalAttr(attrs map[string]string, key, currency string) (Sum, error) {
	raw, ok := attrs[key]
	if !ok {
		return Sum{}, fmt.Errorf("%w: %s", errBalance, key)
	}
	sum, err := ParseDecimal(raw, currency)
	if err != nil {
		return Sum{}, fmt.Errorf("%w: %s", errBalance, key)
	}
	return sum, nil
}

func methodSelect(body []byte) (map[string]string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	for {
		switch z.Next() {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errBalance)
			}
			return nil, fmt.Errorf("%w: select", errBalance)
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			if string(name) == "select" && attrs["name"] == "method" {
				return attrs, nil
			}
		}
	}
}
