package funpay

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL — адрес, если Options.BaseURL пуст.
	DefaultBaseURL = "https://funpay.com"

	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 2
	defaultBackoffMin = time.Second
	maxBackoff        = 30 * time.Second
	maxBodyBytes      = 8 << 20
)

type sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

type timerSleeper struct{}

func (timerSleeper) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Client — сессия одного продавца. После [New] значение не копируют.
// BaseURL, локаль, User-Agent и golden_key не меняются.
// Сбой сети — [ErrUnauthenticated], [ErrForbidden], [RateLimitedError], [StatusError], [ErrBodyTooLarge] или [ErrParse].
type Client struct {
	httpClient *http.Client
	baseURL    *url.URL
	userAgent  string
	goldenKey  string
	locale     Locale

	maxRetries int
	backoffMin time.Duration
	backoffMax time.Duration
	sleep      sleeper

	mu     sync.Mutex
	csrf   string
	userID int64
}

// New возвращает [Client] по [Options] и не открывает сеть.
// Пустой GoldenKey — [ErrGoldenKeyRequired], пустой UserAgent — [ErrUserAgentRequired], чужая локаль — [ErrLocale], непринятый BaseURL — [ErrBaseURL].
// Уже заданный jar у HTTPClient сохраняется.
func New(opts Options) (*Client, error) {
	key := strings.TrimSpace(opts.GoldenKey)
	if key == "" {
		return nil, ErrGoldenKeyRequired
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		return nil, ErrUserAgentRequired
	}
	if !opts.Locale.valid() {
		return nil, fmt.Errorf("%w: %q", ErrLocale, opts.Locale)
	}
	locale := opts.Locale
	if locale == "" {
		locale = LocaleRU
	}

	rawBase := opts.BaseURL
	if rawBase == "" {
		rawBase = DefaultBaseURL
	}
	base, err := parseBaseURL(rawBase)
	if err != nil {
		return nil, scrub(key, err)
	}

	retries := defaultMaxRetries
	if opts.MaxRetries != nil {
		if *opts.MaxRetries < 0 {
			return nil, fmt.Errorf("%w: max retries", ErrArgument)
		}
		retries = *opts.MaxRetries
	}

	backoffMin := opts.RetryBackoffMin
	if backoffMin == 0 {
		backoffMin = defaultBackoffMin
	}
	if backoffMin < 0 {
		return nil, fmt.Errorf("%w: retry backoff", ErrArgument)
	}
	backoffMax := opts.RetryBackoffMax
	if backoffMax == 0 || backoffMax > maxBackoff {
		backoffMax = maxBackoff
	}
	if backoffMax < 0 {
		return nil, fmt.Errorf("%w: retry backoff", ErrArgument)
	}
	if backoffMin > backoffMax {
		backoffMin = backoffMax
	}

	hc, err := prepareClient(opts.HTTPClient, base, key)
	if err != nil {
		return nil, err
	}

	return &Client{
		httpClient: hc,
		baseURL:    base,
		userAgent:  ua,
		goldenKey:  key,
		locale:     locale,
		maxRetries: retries,
		backoffMin: backoffMin,
		backoffMax: backoffMax,
		sleep:      timerSleeper{},
	}, nil
}

func parseBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBaseURL, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("%w: scheme and host are required", ErrBaseURL)
	}
	return u, nil
}

func scrub(secret string, err error) error {
	if err == nil || secret == "" || !strings.Contains(err.Error(), secret) {
		return err
	}
	if errors.Is(err, ErrBaseURL) {
		return fmt.Errorf("%w: invalid", ErrBaseURL)
	}
	return errors.New(strings.ReplaceAll(err.Error(), secret, "redacted"))
}

func prepareClient(hc *http.Client, base *url.URL, goldenKey string) (*http.Client, error) {
	if hc == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return nil, fmt.Errorf("funpay: cookie jar: %w", err)
		}
		hc = &http.Client{Timeout: defaultTimeout, Jar: jar}
		seedGoldenKey(jar, base, goldenKey)
		return hc, nil
	}
	if hc.Jar == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return nil, fmt.Errorf("funpay: cookie jar: %w", err)
		}
		hc.Jar = jar
	}
	seedGoldenKey(hc.Jar, base, goldenKey)
	return hc, nil
}

func seedGoldenKey(jar http.CookieJar, base *url.URL, goldenKey string) {
	jar.SetCookies(base, []*http.Cookie{{
		Name:   "golden_key",
		Value:  goldenKey,
		Path:   "/",
		Secure: base.Scheme == "https",
	}})
}

func (c *Client) setSession(csrf string, userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.csrf = csrf
	c.userID = userID
}

func (c *Client) session() (string, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.csrf, c.userID
}
