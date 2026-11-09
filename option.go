package funpay

import (
	"net/http"
	"time"
)

// Locale — язык страниц funpay.com.
type Locale string

const (
	// LocaleRU — русский, язык по умолчанию.
	LocaleRU Locale = "ru"
	// LocaleEN — английский язык страниц.
	LocaleEN Locale = "en"
	// LocaleUK — украинский язык страниц.
	LocaleUK Locale = "uk"
)

// Options задаёт [Client]. GoldenKey и UserAgent обязательны.
type Options struct {
	// HTTPClient выполняет запросы. nil значит клиент с таймаутом 30s.
	HTTPClient *http.Client
	// BaseURL — адрес площадки. Пустая строка значит [DefaultBaseURL].
	BaseURL string
	// GoldenKey — секрет сессии.
	GoldenKey string
	// UserAgent — обязательный заголовок запросов.
	UserAgent string
	// Locale — язык страниц. Пустая строка значит русский.
	Locale Locale

	// MaxRetries — сколько раз повторить запрос после 429.
	// nil означает 2. Указатель на 0 отключает повтор.
	MaxRetries *int

	// RetryBackoffMin — нижняя пауза повтора после 429. Нуль значит 1s.
	// Если она больше верхней, опускается до верхней. Отрицательное значение — [ErrArgument].
	RetryBackoffMin time.Duration
	// RetryBackoffMax — верхняя пауза повтора после 429. Нуль и значение выше 30s становятся 30s.
	// Отрицательное значение — [ErrArgument].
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
