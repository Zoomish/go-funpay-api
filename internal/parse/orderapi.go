package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type OrderData struct {
	ID          string
	Status      string
	Minor       int64
	Currency    string
	Quantity    int64
	BuyerID     int64
	BuyerName   string
	SellerID    int64
	SellerName  string
	ChatNode    string
	NodeID      int64
	GameID      int64
	Description string
	Player      string
	Secrets     []string
	Review      *OrderReview
}

type OrderReview struct {
	Rating int
	Text   string
	Reply  string
	Hidden bool
}

func ParseOrder(body []byte, orderID string) (OrderData, error) {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' || !json.Valid(trim) {
		return OrderData{}, fmt.Errorf("%w: json", errOrder)
	}
	var doc struct {
		Status string                     `json:"status"`
		Data   map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil {
		return OrderData{}, fmt.Errorf("%w: json", errOrder)
	}
	if doc.Status != "SUCCESS" {
		return OrderData{}, fmt.Errorf("%w: status", errOrder)
	}
	raw, ok := doc.Data[orderID]
	if !ok {
		return OrderData{}, fmt.Errorf("%w: missing", errOrder)
	}
	var row struct {
		UID      string `json:"order_uid"`
		Status   string `json:"status"`
		Currency string `json:"currency"`
		Amount   string `json:"amount"`
		Game     struct {
			ID int64 `json:"game_id"`
		} `json:"game"`
		Section struct {
			LocalID int64 `json:"local_id"`
		} `json:"section"`
		Buyer struct {
			ID   int64  `json:"user_id"`
			Name string `json:"name"`
		} `json:"buyer"`
		Seller struct {
			ID   int64  `json:"user_id"`
			Name string `json:"name"`
		} `json:"seller"`
		Chat struct {
			Node string `json:"node_name"`
		} `json:"chat"`
		Review   json.RawMessage `json:"review"`
		TypeData struct {
			Amount json.RawMessage `json:"amount"`
			Player string          `json:"player"`
			Fields map[string]struct {
				Value json.RawMessage `json:"value"`
			} `json:"fields"`
			Secrets []struct {
				Value string `json:"value"`
			} `json:"secrets"`
		} `json:"type_data"`
	}
	if err := json.Unmarshal(raw, &row); err != nil {
		return OrderData{}, fmt.Errorf("%w: json", errOrder)
	}
	sum, err := ParseDecimal(row.Amount, row.Currency)
	if err != nil {
		return OrderData{}, err
	}
	out := OrderData{
		ID:         row.UID,
		Status:     row.Status,
		Minor:      sum.Minor,
		Currency:   sum.Currency,
		Quantity:   quantityOf(row.TypeData.Amount),
		BuyerID:    row.Buyer.ID,
		BuyerName:  row.Buyer.Name,
		SellerID:   row.Seller.ID,
		SellerName: row.Seller.Name,
		ChatNode:   row.Chat.Node,
		NodeID:     row.Section.LocalID,
		GameID:     row.Game.ID,
		Player:     row.TypeData.Player,
	}
	if row.UID == "" {
		out.ID = orderID
	}
	if field, ok := row.TypeData.Fields["summary"]; ok {
		out.Description = localized(field.Value)
	}
	for _, secret := range row.TypeData.Secrets {
		if secret.Value != "" {
			out.Secrets = append(out.Secrets, secret.Value)
		}
	}
	out.Review = reviewOf(row.Review)
	return out, nil
}

func quantityOf(raw json.RawMessage) int64 {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var text string
	if raw[0] == '"' {
		if json.Unmarshal(raw, &text) != nil {
			return 0
		}
	} else {
		text = string(raw)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(strings.Split(text, ".")[0]), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func localized(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var loc struct {
		RU string `json:"ru"`
		EN string `json:"en"`
	}
	if json.Unmarshal(raw, &loc) != nil {
		return ""
	}
	if strings.TrimSpace(loc.RU) != "" {
		return loc.RU
	}
	return loc.EN
}

func reviewOf(raw json.RawMessage) *OrderReview {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var row struct {
		Text   json.RawMessage `json:"text"`
		Rating json.RawMessage `json:"rating"`
		Reply  json.RawMessage `json:"reply"`
		Hidden bool            `json:"hidden"`
	}
	if json.Unmarshal(raw, &row) != nil {
		return nil
	}
	text := jsonString(row.Text)
	reply := jsonString(row.Reply)
	rating := jsonNumber(row.Rating)
	if text == "" && reply == "" && rating == 0 {
		return nil
	}
	return &OrderReview{Rating: rating, Text: text, Reply: reply, Hidden: row.Hidden}
}

func jsonString(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func jsonNumber(raw json.RawMessage) int {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return v
}
