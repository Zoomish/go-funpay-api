package parse

import (
	"errors"
	"os"
	"testing"
)

func TestParseAppDataFixture(t *testing.T) {
	body, err := os.ReadFile("../../testdata/home.html")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseAppData(body)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != 42 || got.CSRF != "csrf-from-home" || got.Locale != "ru" {
		t.Fatalf("%#v", got)
	}
}

func TestParseAppData(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		body    string
		userID  int64
		csrf    string
		locale  string
		wantErr bool
	}{
		{
			name:   "escaped",
			body:   `<body data-app-data="{&quot;userId&quot;:7,&quot;csrf-token&quot;:&quot;tok&quot;,&quot;locale&quot;:&quot;en&quot;}">`,
			userID: 7,
			csrf:   "tok",
			locale: "en",
		},
		{
			name:    "no attr",
			body:    `<body class="x"></body>`,
			wantErr: true,
		},
		{
			name:    "empty object",
			body:    `<body data-app-data="{}"></body>`,
			wantErr: true,
		},
		{
			name:    "zero user",
			body:    `<body data-app-data='{"userId":0,"csrf-token":"t","locale":"ru"}'></body>`,
			wantErr: true,
		},
		{
			name:    "empty csrf",
			body:    `<body data-app-data='{"userId":3,"csrf-token":"","locale":"ru"}'></body>`,
			wantErr: true,
		},
		{
			name:    "broken json",
			body:    `<body data-app-data="{"></body>`,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseAppData([]byte(tt.body))
			if tt.wantErr {
				if !errors.Is(err, errAppData) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != tt.userID || got.CSRF != tt.csrf || got.Locale != tt.locale {
				t.Fatalf("%#v", got)
			}
		})
	}
}
