package transport

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

type brandingService interface {
	GetActive(ctx context.Context) (*domain.Branding, error)
}

// BrandingHandler serves the public installation branding configuration.
type BrandingHandler struct {
	svc brandingService
}

// NewBrandingHandler creates a BrandingHandler.
func NewBrandingHandler(svc brandingService) *BrandingHandler {
	return &BrandingHandler{svc: svc}
}

// RegisterRoutes mounts the public branding route.
func (h *BrandingHandler) RegisterRoutes(r chi.Router) {
	r.Get("/system/branding", h.get)
}

func (h *BrandingHandler) get(w http.ResponseWriter, r *http.Request) {
	branding, err := h.svc.GetActive(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{
		"name":        branding.Name,
		"app_name":    branding.AppName,
		"theme_color": branding.ThemeColor,
		"logo_url":    branding.LogoURL,
	})
}
