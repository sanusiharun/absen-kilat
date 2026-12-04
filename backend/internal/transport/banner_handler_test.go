package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
)

func TestBannerCRUD(t *testing.T) {
	pool, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "banner.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	h := NewBannerHandler(repo.NewBannerRepository(pool))
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	h.RegisterAdminRoutes(r)

	do := func(method, path, body string, want int) (out struct {
		Data struct {
			Banner  domain.Banner   `json:"banner"`
			Banners []domain.Banner `json:"banners"`
		} `json:"data"`
	}) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	do("POST", "/admin/banners", `{"title":" ","body":"x"}`, http.StatusUnprocessableEntity)
	do("POST", "/admin/banners", `{"title":"x"}`, http.StatusUnprocessableEntity)
	do("POST", "/admin/banners", `{"title":"`+strings.Repeat("a", 121)+`","body":"x"}`, http.StatusUnprocessableEntity)
	do("POST", "/admin/banners", `{"title":"x","body":"x"}{}`, http.StatusBadRequest)

	do("POST", "/admin/banners", `{"title":"Lama","body":"isi"}`, http.StatusCreated)
	id := do("POST", "/admin/banners", `{"title":"Baru","body":"isi"}`, http.StatusCreated).Data.Banner.ID
	if got := do("GET", "/banners", "", 200).Data.Banners; len(got) != 2 || got[0].Title != "Baru" {
		t.Fatalf("want newest first, got %+v", got)
	}

	patched := do("PATCH", "/admin/banners/"+id, `{"active":false}`, 200).Data.Banner
	if patched.Active || patched.Title != "Baru" {
		t.Fatalf("partial patch broken: %+v", patched)
	}
	if got := do("GET", "/banners", "", 200).Data.Banners; len(got) != 1 || got[0].Title != "Lama" {
		t.Fatalf("inactive banner must be hidden: %+v", got)
	}
	if got := do("GET", "/admin/banners", "", 200).Data.Banners; len(got) != 2 {
		t.Fatalf("admin must see inactive: %+v", got)
	}

	do("DELETE", "/admin/banners/"+id, "", 200)
	do("DELETE", "/admin/banners/"+id, "", http.StatusNotFound)
	do("PATCH", "/admin/banners/"+id, `{"active":true}`, http.StatusNotFound)
}

func TestBannerAdminRoutesAreMapped(t *testing.T) {
	for route, want := range map[[2]string]string{
		{"GET", "/admin/banners"}:         "menu.pengaturan.view",
		{"POST", "/admin/banners"}:        "menu.pengaturan.update",
		{"PATCH", "/admin/banners/{id}"}:  "menu.pengaturan.update",
		{"DELETE", "/admin/banners/{id}"}: "menu.pengaturan.update",
	} {
		if got, _ := authz.PermissionFor(route[0], route[1]); got != want {
			t.Fatalf("%v = %q, want %q", route, got, want)
		}
	}
}
