package parse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type CalcMethod struct {
	Name  string
	Price string
	Unit  string
	Pos   int
}

func ParseCalc(body []byte) ([]CalcMethod, error) {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 || trim[0] != '{' || !json.Valid(trim) {
		return nil, fmt.Errorf("%w: json", errOffer)
	}
	var doc struct {
		Methods json.RawMessage `json:"methods"`
	}
	if err := json.Unmarshal(trim, &doc); err != nil {
		return nil, fmt.Errorf("%w: json", errOffer)
	}
	raw := bytes.TrimSpace(doc.Methods)
	if len(raw) == 0 || raw[0] != '[' {
		return nil, fmt.Errorf("%w: methods", errOffer)
	}
	var rows []struct {
		Name  string          `json:"name"`
		Price json.RawMessage `json:"price"`
		Unit  string          `json:"unit"`
		Pos   json.RawMessage `json:"pos"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("%w: methods", errOffer)
	}
	out := make([]CalcMethod, 0, len(rows))
	for _, row := range rows {
		price, ok := jsonScalar(row.Price)
		if !ok {
			return nil, fmt.Errorf("%w: price", errOffer)
		}
		pos, err := jsonNumber(row.Pos)
		if err != nil {
			return nil, fmt.Errorf("%w: pos", errOffer)
		}
		out = append(out, CalcMethod{
			Name:  strings.TrimSpace(row.Name),
			Price: price,
			Unit:  strings.TrimSpace(row.Unit),
			Pos:   pos,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Pos < out[j].Pos
	})
	return out, nil
}

func jsonScalar(raw json.RawMessage) (string, bool) {
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 || string(trim) == "null" {
		return "", false
	}
	if trim[0] == '"' {
		var s string
		if err := json.Unmarshal(trim, &s); err != nil {
			return "", false
		}
		return s, true
	}
	return string(trim), true
}
