package parse

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	htmlparser "golang.org/x/net/html"
)

type MyOffer struct {
	ID     int64
	Title  string
	Amount int64
	Price  Sum
	Active bool
}

type PublicOffer struct {
	ID     int64
	Seller string
	Online bool
	Auto   bool
	Title  string
	Traits map[string]string
	Amount int64
	Price  Sum
}

func ParseMyOffers(body []byte) ([]MyOffer, error) {
	cards, sawFrame, sawShell, sawUser, err := walkOffers(body, false)
	if err != nil {
		return nil, err
	}
	if !sawFrame {
		if sawShell && sawUser {
			return []MyOffer{}, nil
		}
		return nil, fmt.Errorf("%w: list", errPage)
	}
	out := make([]MyOffer, 0, len(cards))
	for _, card := range cards {
		out = append(out, MyOffer{
			ID:     card.id,
			Title:  card.title,
			Amount: card.amount,
			Price:  card.price,
			Active: card.active,
		})
	}
	return out, nil
}

func ParseCatalog(body []byte) ([]PublicOffer, error) {
	cards, sawFrame, _, _, err := walkOffers(body, true)
	if err != nil {
		return nil, err
	}
	if !sawFrame {
		return nil, fmt.Errorf("%w: list", errPage)
	}
	out := make([]PublicOffer, 0, len(cards))
	for _, card := range cards {
		if card.seller == "" {
			return nil, fmt.Errorf("%w: seller", errPage)
		}
		out = append(out, PublicOffer{
			ID:     card.id,
			Seller: card.seller,
			Online: card.online,
			Auto:   card.auto,
			Title:  card.title,
			Traits: card.traits,
			Amount: card.amount,
			Price:  card.price,
		})
	}
	return out, nil
}

type offerCard struct {
	id        int64
	title     string
	seller    string
	amount    int64
	price     Sum
	active    bool
	online    bool
	auto      bool
	traits    map[string]string
	dataS     string
	sawAmount bool
	sawPrice  bool
}

func walkOffers(body []byte, public bool) (cards []offerCard, sawFrame, sawShell, sawUser bool, err error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var card *offerCard
	itemDepth := 0
	field := ""
	fieldDepth := 0
	var buf strings.Builder
	inHeader := false
	headerDepth := 0
	sawAmountColumn := false
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, false, false, false, fmt.Errorf("%w: html", errPage)
			}
			if card != nil {
				return nil, false, false, false, fmt.Errorf("%w: card", errPage)
			}
			return cards, sawFrame, sawShell, sawUser, nil
		case htmlparser.TextToken:
			if field != "" {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if card != nil {
				if opensScope(tt, tag) {
					itemDepth++
					if field != "" {
						fieldDepth++
						continue
					}
					switch {
					case tag == "div" && hasClass(attrs["class"], "tc-desc-text"):
						field = "title"
					case tag == "div" && hasClass(attrs["class"], "tc-amount"):
						field = "amount"
					case tag == "div" && hasClass(attrs["class"], "tc-price"):
						field = "price"
						card.dataS = strings.TrimSpace(attrs["data-s"])
					case tag == "div" && hasClass(attrs["class"], "media-user-name"):
						field = "seller"
					default:
						continue
					}
					fieldDepth = 1
					buf.Reset()
				}
				continue
			}
			if tag == "body" {
				if _, ok := attrs["data-app-data"]; ok {
					sawShell = true
				}
			}
			if tag == "div" && hasClass(attrs["class"], "user-link-name") {
				sawUser = true
			}
			openedHeader := inHeader
			if tag == "div" && hasClass(attrs["class"], "tc-header") {
				inHeader = true
			}
			if inHeader && opensScope(tt, tag) {
				if openedHeader {
					headerDepth++
				} else {
					headerDepth = 1
				}
			}
			if inHeader && tag == "div" && hasClass(attrs["class"], "tc-amount") {
				sawAmountColumn = true
			}
			if tag == "div" && hasClass(attrs["class"], "showcase-table") {
				sawFrame = true
			}
			if tag == "a" && hasClass(attrs["class"], "tc-item") {
				id, ok := cardID(attrs)
				if !ok {
					return nil, false, false, false, fmt.Errorf("%w: id", errPage)
				}
				card = &offerCard{
					id:     id,
					active: !hasClass(attrs["class"], "warning"),
					online: attrs["data-online"] == "1",
					auto:   attrs["data-auto"] == "1",
					traits: cardTraits(attrs),
				}
				itemDepth = 1
			}
		case htmlparser.EndTagToken:
			if inHeader {
				headerDepth--
				if headerDepth == 0 {
					inHeader = false
				}
			}
			if card == nil {
				continue
			}
			if field != "" {
				fieldDepth--
				if fieldDepth == 0 {
					text := strings.TrimSpace(buf.String())
					switch field {
					case "title":
						card.title = text
					case "seller":
						card.seller = text
					case "amount":
						n, err := strconv.ParseInt(stripGroups(text), 10, 64)
						if err != nil {
							return nil, false, false, false, fmt.Errorf("%w: amount", errPage)
						}
						card.amount = n
						card.sawAmount = true
					case "price":
						sum, err := cardPrice(text, card.dataS, public)
						if err != nil {
							return nil, false, false, false, err
						}
						card.price = sum
						card.sawPrice = true
					}
					field = ""
					buf.Reset()
				}
			}
			itemDepth--
			if itemDepth == 0 {
				if !card.sawAmount && sawAmountColumn {
					return nil, false, false, false, fmt.Errorf("%w: amount", errPage)
				}
				if !card.sawPrice || card.price.Currency == "" {
					return nil, false, false, false, fmt.Errorf("%w: price", errPage)
				}
				if public && card.seller == "" {
					return nil, false, false, false, fmt.Errorf("%w: seller", errPage)
				}
				cards = append(cards, *card)
				card = nil
			}
		}
	}
}

func cardTraits(attrs map[string]string) map[string]string {
	var traits map[string]string
	for key, value := range attrs {
		name, ok := strings.CutPrefix(key, "data-f-")
		if !ok || name == "" {
			continue
		}
		if traits == nil {
			traits = map[string]string{}
		}
		traits[name] = strings.TrimSpace(value)
	}
	return traits
}

func cardPrice(text, dataS string, requireData bool) (Sum, error) {
	display, err := ParseDisplay(text)
	if err != nil {
		return Sum{}, err
	}
	if strings.TrimSpace(dataS) == "" {
		if requireData {
			return Sum{}, fmt.Errorf("%w: price", errPage)
		}
		return display, nil
	}
	return ParseMajor(dataS, display.Currency)
}

func cardID(attrs map[string]string) (int64, bool) {
	if id, ok := positiveID(attrs["data-offer"]); ok {
		return id, true
	}
	href := strings.TrimSpace(attrs["href"])
	if href == "" {
		return 0, false
	}
	u, err := url.Parse(href)
	if err != nil {
		return 0, false
	}
	for _, key := range []string{"offer", "id"} {
		if id, ok := positiveID(u.Query().Get(key)); ok {
			return id, true
		}
	}
	return 0, false
}

func positiveID(raw string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
