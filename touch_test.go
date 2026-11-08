package funpay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTouch(t *testing.T) {
	t.Parallel()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	if err := c.Touch(context.Background()); err != nil || path != "/" {
		t.Fatalf("touch %v %s", err, path)
	}
}
