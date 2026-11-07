package funpay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoClosesBody(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "no")
	}))
	t.Cleanup(srv.Close)

	closes := &atomic.Int32{}
	hc := srv.Client()
	hc.Transport = closeTransport{base: hc.Transport, n: closes}
	c := testClient(t, srv, Options{HTTPClient: hc})

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/secret"})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("got %v", err)
	}
	if closes.Load() != 1 {
		t.Fatalf("closes %d", closes.Load())
	}
}

func TestDoBodyLimit(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxBodyBytes+1))
	}))
	t.Cleanup(srv.Close)

	closes := &atomic.Int32{}
	hc := srv.Client()
	hc.Transport = closeTransport{base: hc.Transport, n: closes}
	c := testClient(t, srv, Options{HTTPClient: hc})

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/"})
	if !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("got %v", err)
	}
	if closes.Load() != 1 {
		t.Fatalf("closes %d", closes.Load())
	}
}

func TestDoForbidden(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	c.sleep = &recordSleep{}

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/x"})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestDoLoginRedirect(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("/account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "login")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	_, _, body, final, err := c.do(context.Background(), request{method: http.MethodGet, path: "/orders"})
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if final == nil || !strings.Contains(final.Path, "/account/login") {
		t.Fatalf("final %#v", final)
	}
	if string(body) != "login" {
		t.Fatalf("body %q", body)
	}
}

func TestDoJSON(t *testing.T) {
	t.Parallel()
	const key = "SECRET"
	tests := []struct {
		name    string
		body    string
		status  int
		json    bool
		wantErr error
		message string
		code    string
	}{
		{name: "error string", body: `{"error":"nope"}`, status: http.StatusOK, json: true, message: "nope"},
		{name: "errors string", body: `{"errors":"bad"}`, status: http.StatusOK, json: true, message: "bad"},
		{name: "errors array", body: `{"errors":["x","y"]}`, status: http.StatusOK, json: true, message: "x; y"},
		{name: "error object", body: `{"error":{"code":"E","message":"m"}}`, status: http.StatusOK, json: true, message: "m", code: "E"},
		{name: "field errors", body: `{"errors":{"price":"bad"}}`, status: http.StatusOK, json: true, message: "price=bad"},
		{name: "empty errors", body: `{"errors":[]}`, status: http.StatusOK, json: true},
		{name: "success status", body: `{"status":"SUCCESS"}`, status: http.StatusOK, json: true},
		{name: "array", body: `[1,2]`, status: http.StatusOK, json: true},
		{name: "broken", body: `{`, status: http.StatusOK, json: true, wantErr: ErrParse},
		{name: "raw error ignored", body: `{"error":"nope"}`, status: http.StatusOK, json: false},
		{name: "secret", body: `{"error":"leak SECRET"}`, status: http.StatusOK, json: true, message: "leak redacted"},
		{name: "status", body: `oops`, status: http.StatusInternalServerError, wantErr: errStatus(http.StatusInternalServerError)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{GoldenKey: key, UserAgent: "ua"})
			_, _, _, _, err := c.do(context.Background(), request{
				method:     http.MethodGet,
				path:       "/",
				expectJSON: tt.json,
			})
			if tt.message != "" || tt.code != "" {
				var api *APIError
				if !errors.As(err, &api) {
					t.Fatalf("got %v", err)
				}
				if api.Message != tt.message || api.Code != tt.code || api.Status != http.StatusOK {
					t.Fatalf("api %#v", api)
				}
				if strings.Contains(err.Error(), key) {
					t.Fatalf("error leaks golden key: %v", err)
				}
				return
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestDoRateLimitSleepsTwiceThenSucceeds(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	sl := &recordSleep{}
	c.sleep = sl

	status, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/x", idempotent: true})
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusNoContent {
		t.Fatalf("status %d", status)
	}
	got := sl.durations()
	want := []time.Duration{time.Second, 2 * time.Second}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("sleeps %v", got)
	}
}

func TestDoRateLimitCapsBackoff(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{
		RetryBackoffMin: 20 * time.Second,
		RetryBackoffMax: time.Minute,
	})
	if c.backoffMax != maxBackoff {
		t.Fatalf("cap %s", c.backoffMax)
	}
	sl := &recordSleep{}
	c.sleep = sl

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/", idempotent: true})
	var rl *RateLimitedError
	if !errors.As(err, &rl) || !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if rl.RetryAfter != maxBackoff {
		t.Fatalf("retry after %s", rl.RetryAfter)
	}
	got := sl.durations()
	if len(got) != 2 || got[0] != 20*time.Second || got[1] != maxBackoff {
		t.Fatalf("sleeps %v", got)
	}
	if strings.Contains(err.Error(), "golden-test-key") {
		t.Fatalf("error leaks golden key: %v", err)
	}
}

func TestDoRateLimitHonorsRetryAfter(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	one := 1
	c := testClient(t, srv, Options{MaxRetries: &one, RetryBackoffMin: 8 * time.Second})
	sl := &recordSleep{}
	c.sleep = sl

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/", idempotent: true})
	if err != nil {
		t.Fatal(err)
	}
	got := sl.durations()
	if len(got) != 1 || got[0] != 8*time.Second {
		t.Fatalf("sleeps %v", got)
	}
}

func TestDoRateLimitExtendsToRetryAfter(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	one := 1
	c := testClient(t, srv, Options{MaxRetries: &one})
	sl := &recordSleep{}
	c.sleep = sl

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/", idempotent: true})
	if err != nil {
		t.Fatal(err)
	}
	got := sl.durations()
	if len(got) != 1 || got[0] != maxBackoff {
		t.Fatalf("sleeps %v", got)
	}
}

func TestDoRateLimitMaxRetriesZero(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	zero := 0
	c := testClient(t, srv, Options{MaxRetries: &zero})
	sl := &recordSleep{}
	c.sleep = sl

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/", idempotent: true})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	if d := sl.durations(); len(d) != 0 {
		t.Fatalf("sleeps %v", d)
	}
}

func TestDoRateLimitCancel(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.sleep = sleeperFunc(func(ctx context.Context, d time.Duration) error {
		cancel()
		return ctx.Err()
	})

	_, _, _, _, err := c.do(ctx, request{method: http.MethodGet, path: "/", idempotent: true})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestDoRateLimitNonIdempotent(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	sl := &recordSleep{}
	c.sleep = sl

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodPost, path: "/orders"})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	if d := sl.durations(); len(d) != 0 {
		t.Fatalf("sleeps %v", d)
	}
}

func TestDoSendsUserAgentAndMergesCookies(t *testing.T) {
	t.Parallel()
	var ua atomic.Value
	var cookie atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.Header.Get("User-Agent"))
		http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "sess-1", Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		cookie.Store(r.Header.Get("Cookie"))
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{GoldenKey: "golden-test-key", UserAgent: "Seller/2"})

	ctx := context.Background()
	if _, _, _, _, err := c.do(ctx, request{method: http.MethodGet, path: "/a"}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := c.do(ctx, request{method: http.MethodGet, path: "/b"}); err != nil {
		t.Fatal(err)
	}
	if got := ua.Load(); got != "Seller/2" {
		t.Fatalf("user agent %v", got)
	}
	got, _ := cookie.Load().(string)
	if !strings.Contains(got, "golden_key=golden-test-key") || !strings.Contains(got, "PHPSESSID=sess-1") {
		t.Fatalf("cookie %q", got)
	}
}

func TestDoAndSessionRace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/"})
			if err != nil {
				t.Errorf("do: %v", err)
			}
		}()
		go func(i int) {
			defer wg.Done()
			c.setSession("csrf", int64(i))
			_, _ = c.session()
		}(i)
	}
	wg.Wait()
}

func errStatus(code int) error {
	return &StatusError{Status: code}
}

type closeTransport struct {
	base http.RoundTripper
	n    *atomic.Int32
}

func (t closeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(r)
	if err != nil || resp == nil || resp.Body == nil {
		return resp, err
	}
	resp.Body = countBody{ReadCloser: resp.Body, n: t.n}
	return resp, nil
}

type countBody struct {
	io.ReadCloser
	n *atomic.Int32
}

func (b countBody) Close() error {
	b.n.Add(1)
	return b.ReadCloser.Close()
}

type recordSleep struct {
	mu sync.Mutex
	ds []time.Duration
}

func (s *recordSleep) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.ds = append(s.ds, d)
	s.mu.Unlock()
	return nil
}

func (s *recordSleep) durations() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]time.Duration, len(s.ds))
	copy(out, s.ds)
	return out
}

type sleeperFunc func(context.Context, time.Duration) error

func (f sleeperFunc) Sleep(ctx context.Context, d time.Duration) error {
	return f(ctx, d)
}
