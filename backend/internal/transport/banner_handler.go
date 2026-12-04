package transport

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

const (
	bannerTitleMax = 120
	bannerBodyMax  = 2000
)

// BannerHandler exposes company announcements (issue #11).
type BannerHandler struct{ repo *repo.BannerRepository }

// NewBannerHandler creates a BannerHandler.
func NewBannerHandler(r *repo.BannerRepository) *BannerHandler { return &BannerHandler{repo: r} }

// RegisterRoutes mounts the read route; mount under RequireAuth.
func (h *BannerHandler) RegisterRoutes(r chi.Router) {
	r.Get("/banners", h.list(true))
}

// RegisterAdminRoutes mounts CRUD; mount under RequireAuth + RequireRole + Authorize.
func (h *BannerHandler) RegisterAdminRoutes(r chi.Router) {
	r.Get("/admin/banners", h.list(false))
	r.Post("/admin/banners", h.create)
	r.Patch("/admin/banners/{id}", h.update)
	r.Delete("/admin/banners/{id}", h.delete)
}

type bannerInput struct {
	Title  *string `json:"title"`
	Body   *string `json:"body"`
	Active *bool   `json:"active"`
}

// apply merges the input into b and returns a validation message, "" when valid.
func (in bannerInput) apply(b *domain.Banner) string {
	if in.Title != nil {
		b.Title = strings.TrimSpace(*in.Title)
	}
	if in.Body != nil {
		b.Body = strings.TrimSpace(*in.Body)
	}
	if in.Active != nil {
		b.Active = *in.Active
	}
	if n := utf8.RuneCountInString(b.Title); n == 0 || n > bannerTitleMax {
		return "title wajib diisi, maksimal 120 karakter"
	}
	if n := utf8.RuneCountInString(b.Body); n == 0 || n > bannerBodyMax {
		return "body wajib diisi, maksimal 2000 karakter"
	}
	return ""
}

func (h *BannerHandler) list(activeOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		banners, err := h.repo.List(r.Context(), activeOnly)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteOK(w, map[string]any{"banners": banners})
	}
}

// save decodes the request into b, validates, persists and writes the response.
func (h *BannerHandler) save(w http.ResponseWriter, r *http.Request, b *domain.Banner, create bool) {
	var in bannerInput
	if err := decodeJSON(r, &in); err != nil {
		httpx.WriteHTTPError(w, httpx.ErrBadRequest)
		return
	}
	if msg := in.apply(b); msg != "" {
		httpx.WriteHTTPError(w, httpx.NewHTTPError(http.StatusUnprocessableEntity, "VALIDATION_ERROR", msg))
		return
	}
	persist, write := h.repo.Update, httpx.WriteOK[map[string]any]
	if create {
		persist, write = h.repo.Create, httpx.WriteCreated[map[string]any]
	}
	if err := persist(r.Context(), b); err != nil {
		httpx.WriteError(w, err)
		return
	}
	write(w, map[string]any{"banner": b})
}

func (h *BannerHandler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, &domain.Banner{Active: true}, true)
}

func (h *BannerHandler) update(w http.ResponseWriter, r *http.Request) {
	b, err := h.repo.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.save(w, r, b, false)
}

func (h *BannerHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]bool{"ok": true})
}
