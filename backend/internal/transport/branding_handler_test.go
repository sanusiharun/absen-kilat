package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

func TestBrandingHandlerReturnsActiveBrandContract(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "branding.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	if _, err := pool.ExecContext(ctx, `UPDATE system_branding SET active = 0 WHERE name = 'default'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(ctx, `
		INSERT INTO system_branding (name, app_name, theme_color, logo_url, active)
		VALUES ('brand-one', 'Brand One', '#111111', '/one.svg', 0),
		       ('brand-two', 'Brand Two', '#222222', '/two.svg', 1)`); err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	NewBrandingHandler(service.NewBrandingService(repo.NewBrandingRepository(pool))).RegisterRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/system/branding", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /system/branding = %d: %s", w.Code, w.Body.String())
	}

	var response struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name": "brand-two", "app_name": "Brand Two", "theme_color": "#222222", "logo_url": "/two.svg",
	}
	if len(response.Data) != len(want) {
		t.Fatalf("response data keys = %#v, want exactly %#v", response.Data, want)
	}
	for key, value := range want {
		if response.Data[key] != value {
			t.Errorf("data[%q] = %#v, want %#v", key, response.Data[key], value)
		}
	}
}
