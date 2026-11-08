package funpay

import (
	"net/http"
	"time"
)

// Locale — язык страниц funpay.com.
type Locale string

const (
	// LocaleRU — язык по умолчанию, без префикса в пути.
	LocaleRU Locale = "ru"
	// LocaleEN добавляет /en к страницам, но не к /api/ и /runner/.
	LocaleEN Locale = "en"
	// LocaleUK добавляет /uk к страницам, но не к /api/ и /runner/.
	LocaleUK Locale = "uk"
)

// Options задаёт [Client]. GoldenKey и UserAgent обязательны.
// Нулевая пауза — 1s и 30s. RetryBackoffMax выше 30s режется до 30s.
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
