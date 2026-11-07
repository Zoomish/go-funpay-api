package parse

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strings"

	htmlparser "golang.org/x/net/html"
)

type Game struct {
	ID   int64
	Name string
}

type Node struct {
	GameID int64
	ID     int64
	Name   string
	Chips  bool
}

func ParseGames(body []byte) ([]Game, []Node, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var games []Game
	var nodes []Node
	var (
		inTitle  bool
		titleID  int64
		titleBuf strings.Builder
		inLink   bool
		linkHref string
		linkBuf  strings.Builder
		listGame int64
	)
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, nil, fmt.Errorf("%w: html", errPage)
			}
			if len(games) == 0 {
				return nil, nil, fmt.Errorf("%w: games", errPage)
			}
			return games, nodes, nil
		case htmlparser.TextToken:
			if inLink {
				linkBuf.Write(z.Text())
			} else if inTitle {
				titleBuf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			switch {
			case tag == "div" && hasClass(attrs["class"], "game-title"):
				id, ok := positiveID(attrs["data-id"])
				if !ok {
					return nil, nil, fmt.Errorf("%w: game", errPage)
				}
				inTitle = true
				titleID = id
				titleBuf.Reset()
			case inTitle && tag == "a":
				inLink = true
				linkHref = attrs["href"]
				linkBuf.Reset()
			case tag == "ul" && hasClass(attrs["class"], "list-inline"):
				if id, ok := positiveID(attrs["data-id"]); ok {
					listGame = id
				} else {
					listGame = 0
				}
			case listGame > 0 && tag == "a":
				inLink = true
				linkHref = attrs["href"]
				linkBuf.Reset()
			}
		case htmlparser.EndTagToken:
			tname, _ := z.TagName()
			switch string(tname) {
			case "a":
				if !inLink {
					continue
				}
				text := strings.TrimSpace(linkBuf.String())
				if inTitle {
					if text == "" {
						return nil, nil, fmt.Errorf("%w: game", errPage)
					}
					games = append(games, Game{ID: titleID, Name: text})
				} else if listGame > 0 {
					id, chips, ok := nodeHref(linkHref)
					if ok && text != "" {
						nodes = append(nodes, Node{GameID: listGame, ID: id, Name: text, Chips: chips})
					}
				}
				inLink = false
				linkBuf.Reset()
			case "div":
				if inTitle {
					inTitle = false
				}
			case "ul":
				listGame = 0
			}
		}
	}
}

func nodeHref(raw string) (int64, bool, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return 0, false, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 3 && (parts[0] == "en" || parts[0] == "uk") {
		parts = parts[1:]
	}
	if len(parts) != 2 {
		return 0, false, false
	}
	if parts[0] != "lots" && parts[0] != "chips" {
		return 0, false, false
	}
	id, ok := positiveID(parts[1])
	if !ok {
		return 0, false, false
	}
	return id, parts[0] == "chips", true
}

func ParseBuyerPrices(body []byte) ([]BuyerPrice, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var rows []BuyerPrice
	inTable := false
	tableDepth := 0
	inRow := false
	var cells []string
	cellDepth := 0
	var buf strings.Builder
	sawTable := false
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF {
				return nil, fmt.Errorf("%w: html", errOffer)
			}
			if !sawTable {
				return nil, nil
			}
			return rows, nil
		case htmlparser.TextToken:
			if cellDepth > 0 {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if !inTable {
				if tag == "table" && hasClass(attrs["class"], "table-buyers-prices") {
					inTable = true
					sawTable = true
					tableDepth = 1
				}
				continue
			}
			if opensScope(tt, tag) {
				tableDepth++
			}
			switch tag {
			case "tr":
				inRow = true
				cells = nil
			case "td", "th":
				if inRow && cellDepth == 0 {
					cellDepth = 1
					buf.Reset()
					continue
				}
			}
			if cellDepth > 0 && opensScope(tt, tag) {
				cellDepth++
			}
		case htmlparser.EndTagToken:
			if !inTable {
				continue
			}
			tname, _ := z.TagName()
			tag := string(tname)
			if cellDepth > 0 {
				cellDepth--
				if cellDepth == 0 {
					cells = append(cells, strings.TrimSpace(buf.String()))
					buf.Reset()
				}
			}
			if tag == "tr" && inRow {
				row, ok, err := buyerRow(cells)
				if err != nil {
					return nil, err
				}
				if ok {
					rows = append(rows, row)
				}
				inRow = false
				cells = nil
			}
			tableDepth--
			if tag == "table" || tableDepth == 0 {
				inTable = false
			}
		}
	}
}

type BuyerPrice struct {
	Method string
	Amount Sum
}

func buyerRow(cells []string) (BuyerPrice, bool, error) {
	filled := 0
	var (
		method string
		amount Sum
		found  bool
	)
	for _, cell := range cells {
		if strings.TrimSpace(cell) == "" {
			continue
		}
		filled++
		sum, err := ParseDisplay(cell)
		if err != nil {
			if method == "" {
				method = cell
			}
			continue
		}
		amount = sum
		found = true
	}
	if !found {
		if filled >= 2 {
			return BuyerPrice{}, false, fmt.Errorf("%w: buyer price", errOffer)
		}
		return BuyerPrice{}, false, nil
	}
	if strings.TrimSpace(method) == "" {
		return BuyerPrice{}, false, fmt.Errorf("%w: buyer price", errOffer)
	}
	return BuyerPrice{Method: method, Amount: amount}, true, nil
}
