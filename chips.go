package funpay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Zoomish/go-funpay-api/internal/parse"
)

// ChipForm — поля страницы фишек. Для сохранения источник правды это Fields.
type ChipForm struct {
	NodeID int64
	Fields map[string]string
	// Limits — границы цены по имени поля. Пустая сторона значит, что границы нет.
	Limits map[string]ChipPriceLimit
}

// ChipPriceLimit — границы одного поля цены. Пустая сторона значит, что её нет.
type ChipPriceLimit struct {
	Min string
	Max string
}

// Chips читает форму фишек раздела nodeID.
func (c *Client) Chips(ctx context.Context, nodeID int64) (ChipForm, error) {
	if nodeID <= 0 {
		return ChipForm{}, fmt.Errorf("%w: node id", ErrArgument)
	}
	_, _, body, _, err := c.do(ctx, request{
		method:     http.MethodGet,
		path:       "/chips/" + strconv.FormatInt(nodeID, 10) + "/trade",
		idempotent: true,
	})
	if err != nil {
		return ChipForm{}, err
	}
	fields, limits, err := parse.ParseChipFields(body)
	if err != nil {
		return ChipForm{}, c.parseErr(err)
	}
	out := make(map[string]ChipPriceLimit, len(limits))
	for name, limit := range limits {
		out[name] = ChipPriceLimit{Min: limit.Min, Max: limit.Max}
	}
	return ChipForm{NodeID: nodeID, Fields: fields, Limits: out}, nil
}

// SaveChips сохраняет поля фишек. Запрос не повторяется.
// Непустая цена вне min/max своего поля — [ErrArgument] до сети.
func (c *Client) SaveChips(ctx context.Context, form ChipForm) error {
	if form.NodeID <= 0 {
		return fmt.Errorf("%w: node id", ErrArgument)
	}
	if len(form.Fields) == 0 {
		return fmt.Errorf("%w: fields", ErrArgument)
	}
	if err := chipPrices(form); err != nil {
		return err
	}
	csrf, err := c.csrfToken()
	if err != nil {
		return err
	}
	body := url.Values{}
	for key, value := range form.Fields {
		body.Set(key, value)
	}
	body.Set("csrf_token", csrf)
	status, raw, err := c.postForm(ctx, "/chips/saveOffers", body)
	if err != nil {
		return err
	}
	return jsonAPIResult(status, raw, c.goldenKey)
}

func chipPrices(form ChipForm) error {
	for name, value := range form.Fields {
		if !strings.HasSuffix(name, "[price]") || strings.TrimSpace(value) == "" {
			continue
		}
		limit, ok := form.Limits[name]
		if !ok {
			continue
		}
		if limit.Min != "" {
			order, err := cmpDecimal(value, limit.Min)
			if err != nil || order < 0 {
				return fmt.Errorf("%w: price", ErrArgument)
			}
		}
		if limit.Max != "" {
			order, err := cmpDecimal(value, limit.Max)
			if err != nil || order > 0 {
				return fmt.Errorf("%w: price", ErrArgument)
			}
		}
	}
	return nil
}

func cmpDecimal(a, b string) (int, error) {
	aw, af, err := decimalParts(a)
	if err != nil {
		return 0, err
	}
	bw, bf, err := decimalParts(b)
	if err != nil {
		return 0, err
	}
	if len(af) < len(bf) {
		af += strings.Repeat("0", len(bf)-len(af))
	} else if len(bf) < len(af) {
		bf += strings.Repeat("0", len(af)-len(bf))
	}
	left := strings.TrimLeft(aw+af, "0")
	right := strings.TrimLeft(bw+bf, "0")
	if left == "" {
		left = "0"
	}
	if right == "" {
		right = "0"
	}
	if len(left) != len(right) {
		if len(left) < len(right) {
			return -1, nil
		}
		return 1, nil
	}
	if left < right {
		return -1, nil
	}
	if left > right {
		return 1, nil
	}
	return 0, nil
}

func decimalParts(raw string) (string, string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	if s == "" || strings.Contains(s, "-") || strings.Contains(s, "+") {
		return "", "", fmt.Errorf("digits")
	}
	dot := strings.Contains(s, ".")
	comma := strings.Contains(s, ",")
	if dot && comma {
		return "", "", fmt.Errorf("separator")
	}
	if comma {
		s = strings.ReplaceAll(s, ",", ".")
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || strings.Contains(frac, ".") {
		return "", "", fmt.Errorf("digits")
	}
	if !digits(whole) || (frac != "" && !digits(frac)) {
		return "", "", fmt.Errorf("digits")
	}
	return whole, frac, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
