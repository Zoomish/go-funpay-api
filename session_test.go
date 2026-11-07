package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRefreshLoadsSession(t *testing.T) {
	t.Parallel()
	body := readHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{Locale: LocaleEN})
	if _, err := c.csrfToken(); !errors.Is(err, ErrSession) {
		t.Fatalf("got %v", err)
	}
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	csrf, id := c.session()
	if csrf != "csrf-from-home" || id != 42 {
		t.Fatalf("session %q %d", csrf, id)
	}
	tok, err := c.csrfToken()
	if err != nil || tok != "csrf-from-home" {
		t.Fatalf("token %q %v", tok, err)
	}
	if c.locale != LocaleEN {
		t.Fatalf("locale %s", c.locale)
	}
	if got := c.resolve("/orders", nil); !strings.Contains(got.Path, "/en/orders") {
		t.Fatalf("path %s", got)
	}
}

func TestRefreshDoesNotReplaceSession(t *testing.T) {
	t.Parallel()
	bodies := []string{
		`<html><body></body></html>`,
		`<html><body data-app-data="{}"></body></html>`,
		`<html><body data-app-data='{"userId":0,"csrf-token":"t","locale":"ru"}'></body></html>`,
	}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			t.Cleanup(srv.Close)
			c := testClient(t, srv, Options{})
			c.setSession("keep", 9)
			err := c.Refresh(context.Background())
			if !errors.Is(err, ErrParse) {
				t.Fatalf("got %v", err)
			}
			csrf, id := c.session()
			if csrf != "keep" || id != 9 {
				t.Fatalf("session %q %d", csrf, id)
			}
		})
	}
}

func TestRefreshKeepsGoldenKey(t *testing.T) {
	t.Parallel()
	body := readHome(t)
	var cookie atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "sess-1", Path: "/"})
		_, _ = w.Write(body)
	})
	mux.HandleFunc("GET /next", func(w http.ResponseWriter, r *http.Request) {
		cookie.Store(r.Header.Get("Cookie"))
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{GoldenKey: "golden-test-key"})
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/next", idempotent: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := cookie.Load().(string)
	if !strings.Contains(got, "golden_key=golden-test-key") || !strings.Contains(got, "PHPSESSID=sess-1") {
		t.Fatalf("cookie %q", got)
	}
}

func TestDoRefreshesIdempotentAfterLogin(t *testing.T) {
	t.Parallel()
	body := readHome(t)
	var orders, homes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		if orders.Add(1) == 1 {
			http.Redirect(w, r, "/account/login", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "login")
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		homes.Add(1)
		_, _ = w.Write(body)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodGet, path: "/orders", idempotent: true})
	if err != nil {
		t.Fatal(err)
	}
	if orders.Load() != 2 || homes.Load() != 1 {
		t.Fatalf("orders %d homes %d", orders.Load(), homes.Load())
	}
	csrf, id := c.session()
	if csrf != "csrf-from-home" || id != 42 {
		t.Fatalf("session %q %d", csrf, id)
	}
}

func TestDoDoesNotRefreshMutationAfterLogin(t *testing.T) {
	t.Parallel()
	var posts, homes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		homes.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	_, _, _, _, err := c.do(context.Background(), request{method: http.MethodPost, path: "/orders"})
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if posts.Load() != 1 || homes.Load() != 0 {
		t.Fatalf("posts %d homes %d", posts.Load(), homes.Load())
	}
}

func TestRefreshLoginDoesNotLoop(t *testing.T) {
	t.Parallel()
	var homes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		homes.Add(1)
		http.Redirect(w, r, "/account/login", http.StatusFound)
	})
	mux.HandleFunc("GET /account/login", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "login")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	err := c.Refresh(context.Background())
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v", err)
	}
	if homes.Load() != 1 {
		t.Fatalf("homes %d", homes.Load())
	}
}

func TestRefreshAndSessionRace(t *testing.T) {
	body := readHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := c.Refresh(context.Background()); err != nil {
				t.Errorf("refresh: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			_, _ = c.session()
			_, _ = c.csrfToken()
		}()
	}
	wg.Wait()
}

func readHome(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/home.html")
	if err != nil {
		t.Fatal(err)
	}
	return body
}
