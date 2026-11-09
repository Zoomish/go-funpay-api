package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	htmlparser "golang.org/x/net/html"
)

const (
	TransactionWaiting  = "waiting"
	TransactionComplete = "complete"
	TransactionCancel   = "cancel"
)

type AccountTransaction struct {
	ID         string
	Time       string
	Title      string
	Status     string
	StatusText string
	Minor      int64
	Currency   string
	HasAmount  bool
}

func ParseTransactions(body []byte) ([]AccountTransaction, string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var items []AccountTransaction
	var item *AccountTransaction
	itemDepth := 0
	field := ""
	fieldDepth := 0
	var buf strings.Builder
	sawFrame := false
	cont := ""
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, "", fmt.Errorf("%w: html", errPage)
			}
			if item != nil {
				return nil, "", fmt.Errorf("%w: card", errPage)
			}
			if !sawFrame && len(items) == 0 {
				return nil, "", fmt.Errorf("%w: list", errPage)
			}
			return items, cont, nil
		case htmlparser.TextToken:
			if field != "" {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, has := z.TagName()
			attrs := tagAttrs(z, has)
			tag := string(name)
			if tag == "input" && attrs["name"] == "continue" {
				cont = strings.TrimSpace(attrs["value"])
			}
			if tag == "div" && hasClass(attrs["class"], "dyn-table") {
				sawFrame = true
			}
			if item != nil {
				if opensScope(tt, tag) {
					itemDepth++
					if field != "" {
						fieldDepth++
						continue
					}
					switch {
					case tag == "span" && hasClass(attrs["class"], "tc-date-time"):
						field = "time"
					case tag == "span" && hasClass(attrs["class"], "tc-title"):
						field = "title"
					case tag == "div" && hasClass(attrs["class"], "tc-status"):
						field = "status"
					case tag == "div" && hasClass(attrs["class"], "tc-price"):
						field = "price"
					default:
						continue
					}
					fieldDepth = 1
					buf.Reset()
				}
				continue
			}
			if tag == "div" && hasClass(attrs["class"], "tc-item") && attrs["data-transaction"] != "" {
				sawFrame = true
				item = &AccountTransaction{
					ID:     strings.TrimSpace(attrs["data-transaction"]),
					Status: transactionStatus(attrs["class"]),
				}
				itemDepth = 1
			}
		case htmlparser.EndTagToken:
			if item == nil {
				continue
			}
			if field != "" {
				fieldDepth--
				if fieldDepth == 0 {
					text := strings.TrimSpace(buf.String())
					switch field {
					case "time":
						item.Time = text
					case "title":
						item.Title = text
					case "status":
						item.StatusText = text
					case "price":
						minor, currency, ok := transactionAmount(text)
						if ok {
							item.Minor = minor
							item.Currency = currency
							item.HasAmount = true
						}
					}
					field = ""
					buf.Reset()
				}
			}
			itemDepth--
			if itemDepth == 0 {
				if item.ID == "" {
					return nil, "", fmt.Errorf("%w: id", errPage)
				}
				items = append(items, *item)
				item = nil
			}
		}
	}
}

func transactionStatus(class string) string {
	const prefix = "transaction-status-"
	for _, part := range strings.Fields(class) {
		if rest, ok := strings.CutPrefix(part, prefix); ok && rest != "" {
			return rest
		}
	}
	return ""
}

func transactionAmount(text string) (int64, string, bool) {
	neg := false
	s := strings.TrimSpace(text)
	for _, mark := range []string{"+", "−", "-", "–"} {
		if strings.HasPrefix(s, mark) {
			if mark != "+" {
				neg = true
			}
			s = strings.TrimSpace(strings.TrimPrefix(s, mark))
			break
		}
	}
	sum, err := ParseDisplay(s)
	if err != nil {
		return 0, "", false
	}
	if neg {
		sum.Minor = -sum.Minor
	}
	return sum.Minor, sum.Currency, true
}

func ParseTransaction(body []byte) (AccountTransaction, error) {
	var doc struct {
		Status     string `json:"status"`
		StatusText string `json:"status_text"`
		HTML       string `json:"html"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &doc); err != nil || strings.TrimSpace(doc.Status) == "" {
		return AccountTransaction{}, fmt.Errorf("%w: transaction", errPage)
	}
	item := AccountTransaction{Status: doc.Status, StatusText: doc.StatusText}
	var rest []string
	for _, cell := range tableCells(doc.HTML) {
		if !item.HasAmount {
			minor, currency, ok := transactionAmount(cell)
			if ok {
				item.Minor = minor
				item.Currency = currency
				item.HasAmount = true
				continue
			}
		}
		if cell != "" {
			rest = append(rest, cell)
		}
	}
	if len(rest) > 0 {
		item.Time = rest[0]
	}
	if len(rest) > 1 {
		item.Title = rest[1]
	}
	return item, nil
}

func tableCells(html string) []string {
	z := htmlparser.NewTokenizer(strings.NewReader(html))
	var cells []string
	depth := 0
	var buf strings.Builder
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			return cells
		case htmlparser.TextToken:
			if depth > 0 {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if depth == 0 {
				if tag == "td" && tt != htmlparser.SelfClosingTagToken {
					depth = 1
					buf.Reset()
				}
				continue
			}
			if opensScope(tt, tag) {
				depth++
			}
		case htmlparser.EndTagToken:
			if depth == 0 {
				continue
			}
			name, _ := z.TagName()
			depth--
			if string(name) == "td" && depth == 0 {
				cells = append(cells, strings.TrimSpace(buf.String()))
			}
		}
	}
}

type SavedWallet struct {
	Code      string
	Addresses []string
	Bank      string
	BankName  string
}

func ParseWallets(body []byte) ([]SavedWallet, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var raw string
	var bank, bankName string
	inBank := false
	for {
		tt := z.Next()
		if tt == htmlparser.ErrorToken {
			break
		}
		if tt == htmlparser.EndTagToken {
			name, _ := z.TagName()
			if string(name) == "select" {
				inBank = false
			}
			continue
		}
		if tt != htmlparser.StartTagToken && tt != htmlparser.SelfClosingTagToken {
			continue
		}
		name, has := z.TagName()
		if !has {
			continue
		}
		attrs := tagAttrs(z, true)
		switch string(name) {
		case "div":
			if hasClass(attrs["class"], "withdraw-box") && attrs["data-data"] != "" {
				raw = attrs["data-data"]
			}
		case "select":
			inBank = attrs["name"] == "wallet_extra"
		case "option":
			if inBank && hasClass(attrs["class"], "default") && attrs["value"] != "" {
				bank = attrs["value"]
				bankName = optionLabel(attrs["data-content"])
			}
		}
	}
	if raw == "" {
		return nil, fmt.Errorf("%w: wallets", errPage)
	}
	var doc struct {
		Ext map[string]struct {
			Wallets []string `json:"wallets"`
		} `json:"extCurrencies"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("%w: wallets", errPage)
	}
	var codes []string
	for code := range doc.Ext {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	var out []SavedWallet
	for _, code := range codes {
		item := doc.Ext[code]
		if len(item.Wallets) == 0 && !(code == "fps" && bank != "") {
			continue
		}
		saved := SavedWallet{Code: code, Addresses: append([]string(nil), item.Wallets...)}
		if code == "fps" {
			saved.Bank = bank
			saved.BankName = bankName
		}
		out = append(out, saved)
	}
	return out, nil
}

func optionLabel(content string) string {
	z := htmlparser.NewTokenizer(strings.NewReader(content))
	var b strings.Builder
	for {
		tt := z.Next()
		if tt == htmlparser.ErrorToken {
			return strings.TrimSpace(b.String())
		}
		if tt == htmlparser.TextToken {
			b.Write(z.Text())
		}
	}
}
