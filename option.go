package funpay

import (
	"net/http"
	"time"
)

// Locale — язык страниц funpay.com.
type Locale string

const (
	LocaleRU Locale = "ru"
	LocaleEN Locale = "en"
	LocaleUK Locale = "uk"
)

// Options задаёт клиент. GoldenKey и UserAgent обязательны.
// Ноль в длительностях паузы означает значение по умолчанию: 1s и 30s.
// Потолок паузы 30s действует даже если RetryBackoffMax больше.
type Options struct {
	HTTPClient *http.Client
	BaseURL    string
	GoldenKey  string
	UserAgent  string
	Locale     Locale

	// MaxRetries — сколько раз повторить запрос после 429.
	// nil означает 2. Указатель на 0 отключает повтор.
	MaxRetries *int

	RetryBackoffMin time.Duration
	RetryBackoffMax time.Duration
}

func (l Locale) valid() bool {
	switch l {
	case "", LocaleRU, LocaleEN, LocaleUK:
		return true
	default:
		return false
	}
}
