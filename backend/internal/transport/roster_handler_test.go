package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/service"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// ---- fake service --------------------------------------------------------

type fakeRosterService struct {
	entries     []domain.RosterEntry
	assignments []domain.ShiftAssignment
	err         error

	lastShiftID, lastUserID, lastFrom, lastTo string
	lastIn                                    service.RosterInput
	lastDeleteID                              string
}

func (f *fakeRosterService) Options(context.Context) (domain.RosterOptions, error) {
	return domain.RosterOptions{}, f.err
}

func (f *fakeRosterService) AssignRoster(_ context.Context, in service.RosterInput) ([]domain.ShiftAssignment, error) {
	f.lastIn = in
	if f.err != nil {
		return nil, f.err
	}
	return f.assignments, nil
}

func (f *fakeRosterService) ListRoster(_ context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error) {
	f.lastShiftID, f.lastUserID, f.lastFrom, f.lastTo = shiftID, userID, from, to
	if f.err != nil {
		return nil, f.err
	}
	return f.entries, nil
}

func (f *fakeRosterService) DeleteRoster(_ context.Context, id string) error {
	f.lastDeleteID = id
	return f.err
}

func rosterRouter(svc rosterService) http.Handler {
	r := chi.NewRouter()
	NewRosterHandler(svc).registerRoutes(r)
	return r
}

func doRoster(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// ---- list ------------------------------------------------------------------

// RH1: GET /admin/roster meneruskan query param shift_id/user_id/from/to ke service.
func TestRosterHandler_ListPassesQueryFilters(t *testing.T) {
	svc := &fakeRosterService{entries: []domain.RosterEntry{{
		ShiftAssignment: domain.ShiftAssignment{ID: "a1", ShiftID: "s1", UserID: "u1", StartDate: "2026-12-01", EndDate: "2026-12-31"},
		ShiftCode:       "PAGI", ShiftName: "Shift Pagi", UserName: "Budi",
	}}}
	rec := doRoster(t, rosterRouter(svc), http.MethodGet, "/admin/roster?shift_id=s1&user_id=u1&from=2026-12-01&to=2026-12-31", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if svc.lastShiftID != "s1" || svc.lastUserID != "u1" || svc.lastFrom != "2026-12-01" || svc.lastTo != "2026-12-31" {
		t.Fatalf("filter tidak diteruskan: shift=%q user=%q from=%q to=%q", svc.lastShiftID, svc.lastUserID, svc.lastFrom, svc.lastTo)
	}
	var out struct {
		Data struct {
			Roster []struct {
				ShiftCode string `json:"shift_code"`
				UserName  string `json:"user_name"`
			} `json:"roster"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Data.Roster) != 1 || out.Data.Roster[0].ShiftCode != "PAGI" || out.Data.Roster[0].UserName != "Budi" {
		t.Fatalf("payload tak terduga: %s", rec.Body.String())
	}
}

// ---- create (bulk) ---------------------------------------------------------

// RH2: POST /admin/roster dengan beberapa user_ids membuat 201 + proyeksi penugasan.
func TestRosterHandler_CreateBulkReturns201(t *testing.T) {
	svc := &fakeRosterService{assignments: []domain.ShiftAssignment{
		{ID: "a1", ShiftID: "s1", UserID: "u1", StartDate: "2026-12-01", EndDate: "2026-12-31"},
		{ID: "a2", ShiftID: "s1", UserID: "u2", StartDate: "2026-12-01", EndDate: "2026-12-31"},
	}}
	body := `{"shift_id":"s1","user_ids":["u1","u2"],"start_date":"2026-12-01","end_date":"2026-12-31"}`
	rec := doRoster(t, rosterRouter(svc), http.MethodPost, "/admin/roster", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if svc.lastIn.ShiftID != "s1" || len(svc.lastIn.UserIDs) != 2 {
		t.Fatalf("input tidak ter-parse: %+v", svc.lastIn)
	}
	if !strings.Contains(rec.Body.String(), `"id":"a1"`) || !strings.Contains(rec.Body.String(), `"id":"a2"`) {
		t.Fatalf("proyeksi response tak terduga: %s", rec.Body.String())
	}
}

// RH3: body rusak = 400, bukan 500.
func TestRosterHandler_CreateRejectsMalformedJSON(t *testing.T) {
	rec := doRoster(t, rosterRouter(&fakeRosterService{}), http.MethodPost, "/admin/roster", `{"shift_id":`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// RH3b: trailing JSON setelah body valid harus ditolak 400, bukan diterima.
func TestRosterHandler_CreateRejectsTrailingJSON(t *testing.T) {
	body := `{"shift_id":"s1","user_ids":["u1"],"start_date":"2026-12-01","end_date":"2026-12-01"}{"extra":"junk"}`
	rec := doRoster(t, rosterRouter(&fakeRosterService{}), http.MethodPost, "/admin/roster", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

// RH4: error validasi dari service dipetakan ke 422.
func TestRosterHandler_CreateMapsValidationError(t *testing.T) {
	svc := &fakeRosterService{err: pkgerrors.Validation("user_ids", "minimal satu pegawai")}
	rec := doRoster(t, rosterRouter(svc), http.MethodPost, "/admin/roster", `{"shift_id":"s1"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}
}

// ---- delete -----------------------------------------------------------------

// RH5: DELETE memakai id dari path.
func TestRosterHandler_DeleteUsesPathID(t *testing.T) {
	svc := &fakeRosterService{}
	rec := doRoster(t, rosterRouter(svc), http.MethodDelete, "/admin/roster/a1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if svc.lastDeleteID != "a1" {
		t.Fatalf("id = %q, want a1", svc.lastDeleteID)
	}
	if !strings.Contains(rec.Body.String(), `"deleted":true`) {
		t.Fatalf("payload tak terduga: %s", rec.Body.String())
	}
}

// RH6: id tidak ada = 404, bukan 500.
func TestRosterHandler_DeleteMapsNotFound(t *testing.T) {
	svc := &fakeRosterService{err: pkgerrors.NotFound("roster", "a1")}
	rec := doRoster(t, rosterRouter(svc), http.MethodDelete, "/admin/roster/a1", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
}

func TestRosterHandler_DeleteMapsOpenSessionConflict(t *testing.T) {
	svc := &fakeRosterService{err: pkgerrors.ConflictMessage("roster", "id", "a1", domain.ErrAssignmentSessionOpen.Error())}
	rec := doRoster(t, rosterRouter(svc), http.MethodDelete, "/admin/roster/a1", "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), domain.ErrAssignmentSessionOpen.Error()) {
		t.Fatalf("open overnight session: got %d (%s), want 409 with session error", rec.Code, rec.Body)
	}
}

type rosterTestTokenParser struct{}

func (rosterTestTokenParser) ParseAccessToken(token string) (string, error) { return token, nil }

func TestRosterRoutesAndMenuPermissions(t *testing.T) {
	actions := []authz.Action{authz.ActionView, authz.ActionCreate, authz.ActionDelete}
	for _, role := range []domain.UserRole{domain.RoleSuperAdmin, domain.RoleHR, domain.RoleSupervisor, domain.RoleEmployee} {
		for _, denied := range []authz.Action{"", authz.ActionView, authz.ActionCreate, authz.ActionDelete} {
			t.Run(string(role)+"/deny="+string(denied), func(t *testing.T) {
				users := stubUserFetcher{user: &domain.User{ID: "u1", Role: role, IsActive: true}}
				set := authz.Set{}
				for _, action := range actions {
					if action != denied {
						set[authz.Permission("roster", action)] = true
					}
				}
				resolver := authz.NewResolver(rosterTestPermissionStore{set: set})
				router := chi.NewRouter()
				router.Route("/api/v1", func(r chi.Router) {
					r.Use(RequireAuth(rosterTestTokenParser{}))
					NewRosterHandler(&fakeRosterService{}).RegisterAdminRoutes(r, users, resolver)
					NewAccessHandler(resolver, users, nil).RegisterRoutes(r)
				})
				request := func(method, path, body string, authenticated bool) *httptest.ResponseRecorder {
					req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
					if authenticated {
						req.Header.Set("Authorization", "Bearer u1")
					}
					rec := httptest.NewRecorder()
					router.ServeHTTP(rec, req)
					return rec
				}

				eligible := role == domain.RoleSuperAdmin || role == domain.RoleHR
				for _, route := range []struct {
					method, path, body string
					action             authz.Action
					status             int
				}{
					{http.MethodGet, "/admin/roster", "", authz.ActionView, http.StatusOK},
					{http.MethodGet, "/admin/roster/options", "", authz.ActionCreate, http.StatusOK},
					{http.MethodPost, "/admin/roster", `{"shift_id":"s1","user_ids":["u1"],"start_date":"2026-12-01","end_date":"2026-12-01"}`, authz.ActionCreate, http.StatusCreated},
					{http.MethodDelete, "/admin/roster/a1", "", authz.ActionDelete, http.StatusOK},
				} {
					want := route.status
					if !eligible || route.action == denied {
						want = http.StatusForbidden
					}
					if rec := request(route.method, route.path, route.body, true); rec.Code != want {
						t.Errorf("%s %s = %d, want %d: %s", route.method, route.path, rec.Code, want, rec.Body)
					}
					if rec := request(route.method, route.path, route.body, false); rec.Code != http.StatusUnauthorized {
						t.Errorf("unauthenticated %s %s = %d", route.method, route.path, rec.Code)
					}
				}

				rec := request(http.MethodGet, "/me/permissions", "", true)
				var response struct {
					Data struct{ Menus []menuAccess }
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("menu status = %d: %s", rec.Code, rec.Body)
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				if !eligible || denied == authz.ActionView {
					if len(response.Data.Menus) != 0 {
						t.Fatalf("ineligible roster menu: %+v", response.Data.Menus)
					}
					return
				}
				if len(response.Data.Menus) != 1 || response.Data.Menus[0].Key != "roster" {
					t.Fatalf("roster menu missing: %+v", response.Data.Menus)
				}
				var want []string
				for _, action := range actions {
					if action != denied {
						want = append(want, string(action))
					}
				}
				if got := response.Data.Menus[0].Actions; !slices.Equal(got, want) {
					t.Errorf("roster menu actions = %v, want %v", got, want)
				}
			})
		}
	}
}

type rosterTestPermissionStore struct{ set authz.Set }

func (s rosterTestPermissionStore) RolePermissions(context.Context, string) ([]string, error) {
	return s.set.Sorted(), nil
}

func (rosterTestPermissionStore) UserOverrides(context.Context, string) ([]string, []string, error) {
	return nil, nil, nil
}
