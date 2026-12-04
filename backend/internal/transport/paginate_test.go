package transport

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPaginate(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	for query, want := range map[string]string{
		"":                    "[1 2 3 4 5]",
		"limit=2":             "[1 2]",
		"limit=2&offset=4":    "[5]",
		"offset=3":            "[4 5]",
		"limit=2&offset=99":   "[]",
		"limit=0&offset=-1":   "[1 2 3 4 5]",
		"limit=abc&offset=x":  "[1 2 3 4 5]",
		"limit=100000":        "[1 2 3 4 5]",
		"limit=10&offset=100": "[]",
	} {
		got, total := paginate(httptest.NewRequest(http.MethodGet, "/?"+query, nil), items)
		if fmt.Sprint(got) != want || total != len(items) {
			t.Errorf("%q: got %v total %d, want %s total %d", query, got, total, want, len(items))
		}
	}
	got, _ := paginate(httptest.NewRequest(http.MethodGet, "/?limit=100000", nil), make([]int, maxPageLimit+1))
	if len(got) != maxPageLimit {
		t.Errorf("limit tidak dibatasi: %d", len(got))
	}
}
