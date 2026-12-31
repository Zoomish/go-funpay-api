package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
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
	NodeName    string
	NodeID      int64
	GameID      int64
	Description string
	Player      string
	Fields      map[string]string
	Secrets     []string
	OfferID     string
	PaidAt      time.Time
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
		UID      string          `json:"order_uid"`
		Status   string          `json:"status"`
		Currency string          `json:"currency"`
		Amount   string          `json:"amount"`
		PaidAt   json.RawMessage `json:"paid_at"`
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
			Amount  json.RawMessage `json:"amount"`
			Player  string          `json:"player"`
			OfferID json.RawMessage `json:"offer_id"`
			Fields  map[string]struct {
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
	quantity, err := quantityOf(row.TypeData.Amount)
	if err != nil {
		return OrderData{}, err
	}
	review, err := reviewOf(row.Review)
	if err != nil {
		return OrderData{}, err
	}
	offerID, err := offerIDOf(row.TypeData.OfferID)
	if err != nil {
		return OrderData{}, err
	}
	paidAt, err := paidAtOf(row.PaidAt)
	if err != nil {
		return OrderData{}, err
	}
	out := OrderData{
		ID:         row.UID,
		Status:     row.Status,
		Minor:      sum.Minor,
		Currency:   sum.Currency,
		Quantity:   quantity,
		BuyerID:    row.Buyer.ID,
		BuyerName:  row.Buyer.Name,
		SellerID:   row.Seller.ID,
		SellerName: row.Seller.Name,
		NodeName:   row.Chat.Node,
		NodeID:     row.Section.LocalID,
		GameID:     row.Game.ID,
		Player:     row.TypeData.Player,
		Fields:     orderFields(row.TypeData.Fields),
		OfferID:    offerID,
		PaidAt:     paidAt,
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
	out.Review = review
	return out, nil
}

func offerIDOf(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", fmt.Errorf("%w: offer", errOrder)
		}
		text = strings.TrimSpace(text)
	} else {
		text = string(raw)
	}
	if text == "" {
		return "", nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 {
		return "", fmt.Errorf("%w: offer", errOrder)
	}
	if n == 0 {
		return "", nil
	}
	return strconv.FormatInt(n, 10), nil
}

func paidAtOf(raw json.RawMessage) (time.Time, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return time.Time{}, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return time.Time{}, fmt.Errorf("%w: paid", errOrder)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return time.Time{}, nil
	}
	paid, err := time.Parse(time.RFC3339Nano, text)
	if err == nil {
		return paid, nil
	}
	if paidAtWithoutZone(text) {
		return time.Time{}, nil
	}
	return time.Time{}, fmt.Errorf("%w: paid", errOrder)
}

func paidAtWithoutZone(text string) bool {
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if _, err := time.Parse(layout, text); err == nil {
			return true
		}
	}
	return false
}

func quantityOf(raw json.RawMessage) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var text string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, fmt.Errorf("%w: quantity", errOrder)
		}
	} else {
		text = string(raw)
	}
	text = strings.TrimSpace(text)
	whole := text
	if i := strings.IndexByte(text, '.'); i >= 0 {
		frac := text[i+1:]
		if frac == "" || strings.Trim(frac, "0") != "" {
			return 0, fmt.Errorf("%w: quantity", errOrder)
		}
		whole = text[:i]
	}
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: quantity", errOrder)
	}
	return n, nil
}

func orderFields(raw map[string]struct {
	Value json.RawMessage `json:"value"`
}) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for name, field := range raw {
		out[name] = fieldText(field.Value)
	}
	return out
}

func fieldText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	if loc := localized(raw); loc != "" {
		return loc
	}
	return string(raw)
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

func reviewOf(raw json.RawMessage) (*OrderReview, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var row struct {
		Text   json.RawMessage `json:"text"`
		Rating json.RawMessage `json:"rating"`
		Reply  json.RawMessage `json:"reply"`
		Hidden bool            `json:"hidden"`
	}
	if json.Unmarshal(raw, &row) != nil {
		return nil, fmt.Errorf("%w: review", errOrder)
	}
	text := jsonString(row.Text)
	reply := jsonString(row.Reply)
	rating, err := jsonNumber(row.Rating)
	if err != nil {
		return nil, err
	}
	if text == "" && reply == "" && rating == 0 {
		return nil, nil
	}
	return &OrderReview{Rating: rating, Text: text, Reply: reply, Hidden: row.Hidden}, nil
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

func jsonNumber(raw json.RawMessage) (int, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, nil
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0, fmt.Errorf("%w: rating", errOrder)
	}
	v, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("%w: rating", errOrder)
	}
	return v, nil
}
