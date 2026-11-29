package transport

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

type decodeJSONPayload struct {
	Name string `json:"name"`
}

// decodeJSON harus hanya menerima io.EOF sebagai akhir body: body bersih
// diterima, sisa JSON valid maupun sampah tak-valid setelah nilai pertama
// ditolak. Body kosong juga harus ditolak (error dari Decode pertama).
func TestDecodeJSON_OnlyIOEOFEndsBody(t *testing.T) {
	cases := []struct {
		name         string
		body         string
		wantErr      bool
		wantTrailing bool
	}{
		{name: "clean body", body: `{"name":"a"}`, wantErr: false},
		{name: "trailing whitespace is fine", body: `{"name":"a"}  `, wantErr: false},
		{name: "empty body", body: ``, wantErr: true},
		{name: "second valid JSON value", body: `{"name":"a"}{"name":"b"}`, wantErr: true, wantTrailing: true},
		{name: "malformed trailing bytes", body: `{"name":"a"}}garbage`, wantErr: true, wantTrailing: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/x", strings.NewReader(tc.body))
			var v decodeJSONPayload
			err := decodeJSON(r, &v)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantTrailing && !errors.Is(err, errUnexpectedTrailingJSON) {
				t.Fatalf("expected errUnexpectedTrailingJSON, got: %v", err)
			}
		})
	}
}
