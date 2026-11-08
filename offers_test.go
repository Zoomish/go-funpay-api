package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOffers(t *testing.T) {
	t.Parallel()
	const page = `<body data-app-data="{}"><div class="user-link-name">me</div><div class="showcase-table">
<a class="tc-item warning" data-offer="5"><div class="tc-desc-text">lot</div><div class="tc-amount">3</div><div class="tc-price" data-s="10"><div>10 ₽</div></div></a>
</div></body>`
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if _, err := c.Offers(context.Background(), 0); !errors.Is(err, ErrArgument) {
		t.Fatalf("arg %v", err)
	}
	got, err := c.Offers(context.Background(), 927)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/lots/927/trade" || len(got) != 1 || got[0].ID != 5 || got[0].Active || got[0].Price.Minor != 1000 {
		t.Fatalf("path %s %#v", path, got)
	}
}
