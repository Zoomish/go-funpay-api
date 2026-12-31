package funpay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOrder(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"VTWMEWKK":{"order_uid":"VTWMEWKK","game":{"game_id":141},"section":{"local_id":927},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"RUB","amount":"10000.00","status":"refunded","chat":{"node_name":"users-5-9"},"review":{"text":null,"rating":null,"reply":null,"hidden":true},"type_data":{"amount":"1","fields":{"summary":{"value":{"ru":"dragon"}}}}}}}`
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "#VTWMEWKK")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/orders/get" || got.ID != "VTWMEWKK" || got.Status != OrderRefunded || got.Amount.Minor != 1000000 || got.BuyerName != "buyer" || got.NodeName != "users-5-9" || got.Description != "dragon" || got.Review != nil || got.Quantity != 1 {
		t.Fatalf("path %s %#v", path, got)
	}
	if got.OfferID != "" || !got.PaidAt.IsZero() {
		t.Fatalf("empty extras %#v", got)
	}
}

func TestOrderOfferAndPaidAt(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"B98UCE6L":{"order_uid":"B98UCE6L","game":{"game_id":224},"section":{"local_id":2418},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"USD","amount":"0.83","status":"closed","created_at":"2026-12-31T14:28:38Z","paid_at":"2026-12-31T14:28:52Z","chat":{"node_name":"users-5-9"},"type_data":{"amount":"1","player":"Zoomish","offer_id":86790408,"node":{"node_id":2418},"fields":{"quantity":{"value":"50 звёзд"}}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "B98UCE6L")
	if err != nil {
		t.Fatal(err)
	}
	wantPaid := time.Date(2026, 12, 31, 14, 28, 52, 0, time.UTC)
	if got.OfferID != "86790408" || !got.PaidAt.Equal(wantPaid) || got.NodeID != 2418 || got.Player != "Zoomish" {
		t.Fatalf("%#v", got)
	}
}

func TestOrderDoesNotUseSectionAsOffer(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"STAR50":{"order_uid":"STAR50","game":{"game_id":224},"section":{"local_id":2418},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"USD","amount":"0.88","status":"paid","created_at":"2026-12-31T14:28:38Z","chat":{"node_name":"users-5-9"},"type_data":{"amount":"1","node":{"node_id":2418},"fields":{"summary":{"value":{"ru":"50 звёзд, По username"}}}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "STAR50")
	if err != nil {
		t.Fatal(err)
	}
	if got.OfferID != "" || got.NodeID != 2418 || !got.PaidAt.IsZero() {
		t.Fatalf("%#v", got)
	}
}

func TestOrderPaidAtWithoutZone(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"STAR50":{"order_uid":"STAR50","currency":"USD","amount":"0.88","status":"paid","paid_at":"2026-12-31T14:28:52","type_data":{"amount":"1","offer_id":86790408}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "STAR50")
	if err != nil {
		t.Fatal(err)
	}
	if got.OfferID != "86790408" || !got.PaidAt.IsZero() {
		t.Fatalf("%#v", got)
	}
}

func TestOrderKeepsFormFields(t *testing.T) {
	t.Parallel()
	const page = `{"status":"SUCCESS","data":{"STAR50":{"order_uid":"STAR50","game":{"game_id":224},"section":{"local_id":2418},"buyer":{"user_id":5,"name":"buyer"},"seller":{"user_id":9,"name":"seller"},"currency":"USD","amount":"0.88","status":"paid","chat":{"node_name":"users-5-9"},"type_data":{"amount":"1","player":"","fields":{"summary":{"value":{"ru":"50 звёзд, По username"}},"username":{"value":"durov"}}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	got, err := c.Order(context.Background(), "STAR50")
	if err != nil {
		t.Fatal(err)
	}
	if got.Player != "" || got.Fields["username"] != "durov" || got.Fields["summary"] != "50 звёзд, По username" {
		t.Fatalf("%#v", got)
	}
}

func TestOrderProtocol(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"FAIL"}`)
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, srv, Options{})
	_, err := c.Order(context.Background(), "AB")
	var api *APIError
	if !errors.As(err, &api) || api.Message != "FAIL" {
		t.Fatalf("%v", err)
	}
}
