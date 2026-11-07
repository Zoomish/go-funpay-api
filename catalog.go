package funpay

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// Game — игра с главной и её разделы с того же ответа.
type Game struct {
	ID    int64
	Name  string
	Nodes []Node
}

// Node — раздел игры. Chips отличает фишки от лотов: у них разные адреса витрины.
type Node struct {
	ID    int64
	Name  string
	Chips bool
}

// PublicOffer — чужое предложение на витрине.
// Price — цена для покупателя из data-s. Лишние знаки после запятой округляются до сотых.
type PublicOffer struct {
	ID     int64
	Seller string
	Online bool
	Amount int64
	Price  Money
}

// Games читает игры и разделы одним GET /.
// Раздела нет в срезе — его нет в этом ответе, это не [ErrParse].
func (c *Client) Games(ctx context.Context) ([]Game, error) {
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/",
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	games, nodes, err := parse.ParseGames(body)
	if err != nil {
		return nil, c.parseErr(err)
	}
	grouped := make(map[int64][]Node, len(games))
	for _, node := range nodes {
		grouped[node.GameID] = append(grouped[node.GameID], Node{ID: node.ID, Name: node.Name, Chips: node.Chips})
	}
	out := make([]Game, 0, len(games))
	for _, game := range games {
		list := grouped[game.ID]
		if list == nil {
			list = []Node{}
		}
		out = append(out, Game{ID: game.ID, Name: game.Name, Nodes: list})
	}
	return out, nil
}

// Catalog читает чужие предложения раздела. Путь берётся из node.Chips: /chips/ или /lots/.
// Онлайн не отфильтровывается. Тело больше 8 МиБ — [ErrBodyTooLarge], страница не обрезается.
// node.ID <= 0 — [ErrArgument] до сети.
func (c *Client) Catalog(ctx context.Context, node Node) ([]PublicOffer, error) {
	if node.ID <= 0 {
		return nil, fmt.Errorf("%w: node id", ErrArgument)
	}
	kind := "lots"
	if node.Chips {
		kind = "chips"
	}
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/" + kind + "/" + strconv.FormatInt(node.ID, 10) + "/",
		idempotent: true,
	})
	if err != nil {
		return nil, err
	}
	rows, err := parse.ParseCatalog(body)
	if err != nil {
		return nil, c.parseErr(err)
	}
	out := make([]PublicOffer, 0, len(rows))
	for _, row := range rows {
		out = append(out, PublicOffer{
			ID:     row.ID,
			Seller: row.Seller,
			Online: row.Online,
			Amount: row.Amount,
			Price:  Money{Minor: row.Price.Minor, Currency: row.Price.Currency},
		})
	}
	return out, nil
}
