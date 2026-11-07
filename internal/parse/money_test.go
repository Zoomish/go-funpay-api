package parse

import (
	"errors"
	"testing"
)

func TestParseDisplay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw      string
		minor    int64
		currency string
		wantErr  bool
	}{
		{raw: "1 250,50 ₽", minor: 125050, currency: "RUB"},
		{raw: "1250,5 ₽", minor: 125050, currency: "RUB"},
		{raw: "0 ₽", minor: 0, currency: "RUB"},
		{raw: "10,00 $", minor: 1000, currency: "USD"},
		{raw: "2,5 €", minor: 250, currency: "EUR"},
		{raw: "1\u00a0250,50\u00a0₽", minor: 125050, currency: "RUB"},
		{raw: "abc", wantErr: true},
		{raw: "1,250,50 ₽", wantErr: true},
		{raw: "1,505 ₽", wantErr: true},
		{raw: "", wantErr: true},
		{raw: "1.50 ₽", minor: 150, currency: "RUB"},
		{raw: "10 000.00 ₽", minor: 1000000, currency: "RUB"},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			got, err := ParseDisplay(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, errMoney) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Minor != tt.minor || got.Currency != tt.currency {
				t.Fatalf("%#v", got)
			}
		})
	}
}

func TestParseDecimal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw     string
		minor   int64
		wantErr bool
	}{
		{raw: "1250.50", minor: 125050},
		{raw: "1250.5", minor: 125050},
		{raw: "1250", minor: 125000},
		{raw: "", wantErr: true},
		{raw: "1,250", wantErr: true},
		{raw: "12a", wantErr: true},
		{raw: "1250.505", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			got, err := ParseDecimal(tt.raw, "RUB")
			if tt.wantErr {
				if !errors.Is(err, errMoney) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Minor != tt.minor || got.Currency != "RUB" {
				t.Fatalf("%#v", got)
			}
		})
	}
}
