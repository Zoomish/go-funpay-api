package funpay

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		opts Options
		want error
	}{
		{name: "key", opts: Options{UserAgent: "ua"}, want: ErrGoldenKeyRequired},
		{name: "blank key", opts: Options{GoldenKey: "  ", UserAgent: "ua"}, want: ErrGoldenKeyRequired},
		{name: "user agent", opts: Options{GoldenKey: "k"}, want: ErrUserAgentRequired},
		{name: "blank user agent", opts: Options{GoldenKey: "k", UserAgent: " "}, want: ErrUserAgentRequired},
		{name: "locale", opts: Options{GoldenKey: "k", UserAgent: "ua", Locale: "de"}, want: ErrLocale},
		{name: "scheme", opts: Options{GoldenKey: "k", UserAgent: "ua", BaseURL: "ftp://funpay.com"}, want: ErrBaseURL},
		{name: "relative", opts: Options{GoldenKey: "k", UserAgent: "ua", BaseURL: "/funpay"}, want: ErrBaseURL},
		{name: "path", opts: Options{GoldenKey: "k", UserAgent: "ua", BaseURL: "https://funpay.com/en"}, want: ErrBaseURL},
		{name: "query", opts: Options{GoldenKey: "k", UserAgent: "ua", BaseURL: "https://funpay.com?a=1"}, want: ErrBaseURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := New(tt.opts)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestNewErrorHidesGoldenKey(t *testing.T) {
	t.Parallel()
	key := "super-secret-key"
	_, err := New(Options{
		GoldenKey: key,
		UserAgent: "ua",
		BaseURL:   "http://%" + key,
	})
	if !errors.Is(err, ErrBaseURL) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error leaks golden key: %v", err)
	}
}

func TestNewDefaults(t *testing.T) {
	t.Parallel()
	c, err := New(Options{GoldenKey: "k", UserAgent: " ua "})
	if err != nil {
		t.Fatal(err)
	}
	if c.baseURL.String() != DefaultBaseURL {
		t.Fatalf("base %s", c.baseURL)
	}
	if c.locale != LocaleRU {
		t.Fatalf("locale %s", c.locale)
	}
	if c.userAgent != "ua" {
		t.Fatalf("ua %q", c.userAgent)
	}
	if c.maxRetries != defaultMaxRetries {
		t.Fatalf("retries %d", c.maxRetries)
	}
	if c.backoffMin != defaultBackoffMin || c.backoffMax != maxBackoff {
		t.Fatalf("backoff %s %s", c.backoffMin, c.backoffMax)
	}
	if c.httpClient.Timeout != defaultTimeout {
		t.Fatalf("timeout %s", c.httpClient.Timeout)
	}
	if !hasCookie(c.httpClient.Jar.Cookies(c.baseURL), "golden_key", "k") {
		t.Fatal("golden_key cookie missing")
	}
	csrf, userID := c.session()
	if csrf != "" || userID != 0 {
		t.Fatalf("session %q %d", csrf, userID)
	}
}

func TestNewMaxRetriesZeroDisablesRetry(t *testing.T) {
	t.Parallel()
	zero := 0
	c, err := New(Options{GoldenKey: "k", UserAgent: "ua", MaxRetries: &zero})
	if err != nil {
		t.Fatal(err)
	}
	if c.maxRetries != 0 {
		t.Fatalf("retries %d", c.maxRetries)
	}
}

func TestNewClampsBackoff(t *testing.T) {
	t.Parallel()
	c, err := New(Options{
		GoldenKey:       "k",
		UserAgent:       "ua",
		RetryBackoffMin: 2 * time.Minute,
		RetryBackoffMax: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.backoffMax != maxBackoff || c.backoffMin != maxBackoff {
		t.Fatalf("backoff %s %s", c.backoffMin, c.backoffMax)
	}
}

func TestNewKeepsExistingJar(t *testing.T) {
	t.Parallel()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(u, []*http.Cookie{{Name: "kept", Value: "yes", Path: "/"}})
	hc := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	c, err := New(Options{
		GoldenKey:  "gk",
		UserAgent:  "ua",
		BaseURL:    "https://example.com",
		HTTPClient: hc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.httpClient != hc {
		t.Fatal("http client was replaced")
	}
	if hc.Timeout != 5*time.Second {
		t.Fatalf("timeout %s", hc.Timeout)
	}
	if hc.Jar != jar {
		t.Fatal("cookie jar was replaced")
	}
	cookies := jar.Cookies(u)
	if !hasCookie(cookies, "kept", "yes") || !hasCookie(cookies, "golden_key", "gk") {
		t.Fatalf("cookies %#v", cookies)
	}
}

func TestNewInstallsJarWhenMissing(t *testing.T) {
	t.Parallel()
	hc := &http.Client{Timeout: 7 * time.Second}
	c, err := New(Options{
		GoldenKey:  "gk",
		UserAgent:  "ua",
		BaseURL:    "https://example.com",
		HTTPClient: hc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.httpClient != hc {
		t.Fatal("http client was replaced")
	}
	if hc.Jar == nil {
		t.Fatal("jar was not set")
	}
	if hc.Timeout != 7*time.Second {
		t.Fatalf("timeout %s", hc.Timeout)
	}
	u, _ := url.Parse("https://example.com")
	if !hasCookie(hc.Jar.Cookies(u), "golden_key", "gk") {
		t.Fatal("golden_key cookie missing")
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	tests := []struct {
		locale Locale
		path   string
		query  string
		want   string
	}{
		{locale: LocaleEN, path: "/orders/trade", want: "https://funpay.com/en/orders/trade"},
		{locale: LocaleEN, path: "/api/orders/get", want: "https://funpay.com/api/orders/get"},
		{locale: LocaleEN, path: "/runner/", want: "https://funpay.com/runner/"},
		{locale: LocaleEN, path: "/runner", want: "https://funpay.com/runner"},
		{locale: LocaleUK, path: "/api/", want: "https://funpay.com/api/"},
		{locale: LocaleRU, path: "/orders/trade", want: "https://funpay.com/orders/trade"},
		{locale: "", path: "/orders/trade", want: "https://funpay.com/orders/trade"},
		{locale: LocaleUK, path: "/chat", query: "node=1", want: "https://funpay.com/uk/chat?node=1"},
		{locale: LocaleEN, path: "orders/trade", want: "https://funpay.com/en/orders/trade"},
	}
	for _, tt := range tests {
		name := string(tt.locale) + " " + tt.path
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, err := New(Options{GoldenKey: "k", UserAgent: "ua", Locale: tt.locale})
			if err != nil {
				t.Fatal(err)
			}
			var q url.Values
			if tt.query != "" {
				q, err = url.ParseQuery(tt.query)
				if err != nil {
					t.Fatal(err)
				}
			}
			got := c.resolve(tt.path, q)
			if got.String() != tt.want {
				t.Fatalf("got %s want %s", got, tt.want)
			}
		})
	}
}

func hasCookie(cookies []*http.Cookie, name, value string) bool {
	for _, c := range cookies {
		if c.Name == name && c.Value == value {
			return true
		}
	}
	return false
}

func testClient(t *testing.T, srv *httptest.Server, opts Options) *Client {
	t.Helper()
	if opts.GoldenKey == "" {
		opts.GoldenKey = "golden-test-key"
	}
	if opts.UserAgent == "" {
		opts.UserAgent = "Test/1.0"
	}
	if srv != nil {
		opts.BaseURL = srv.URL
		if opts.HTTPClient == nil {
			opts.HTTPClient = srv.Client()
		}
	}
	c, err := New(opts)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	return c
}
