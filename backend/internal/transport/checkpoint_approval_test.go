package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/authz"
	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	"github.com/sanusi/absen-kilat/backend/internal/service"
)

type checkpointEnv struct {
	t     *testing.T
	repo  *repo.CheckpointRepository
	users *repo.UserRepository
	h     *CheckpointHandler
	auth  func(chi.Router)
	// user ids
	sup, otherSup, hr, member, orphan string
}

// newCheckpointEnv mounts the approver routes behind the real role and
// permission middleware with the seeded role templates.
func newCheckpointEnv(t *testing.T) *checkpointEnv {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "approval.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	access := repo.NewAccessRepository(pool)
	if _, err := access.SeedDefaults(ctx); err != nil {
		t.Fatalf("seed access: %v", err)
	}
	e := &checkpointEnv{t: t, repo: repo.NewCheckpointRepository(pool), users: repo.NewUserRepository(pool)}
	add := func(name string, role domain.UserRole, managerID string) string {
		u := &domain.User{Name: name, Email: name + "@example.test", PasswordHash: "x", Role: role, IsActive: true, ManagerID: managerID}
		if err := e.users.Create(ctx, u); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return u.ID
	}
	e.sup = add("sup", domain.RoleSupervisor, "")
	e.otherSup = add("othersup", domain.RoleSupervisor, "")
	e.hr = add("hr", domain.RoleHR, "")
	e.member = add("member", domain.RoleEmployee, e.sup)
	e.orphan = add("orphan", domain.RoleEmployee, "")
	e.h = NewCheckpointHandler(service.NewCheckpointService(e.repo, e.users, time.UTC, 0))
	profile := service.NewProfileService(e.users)
	e.auth = func(r chi.Router) {
		r.Use(RequireRole(profile, domain.RoleSupervisor, domain.RoleSuperAdmin, domain.RoleHR))
		r.Use(Authorize(profile, authz.NewResolver(access)))
	}
	return e
}

func (e *checkpointEnv) pending(userID, date string) string {
	e.t.Helper()
	c := &domain.CheckpointRequest{UserID: userID, Date: date, Reason: "lupa menekan tombol absen"}
	if err := e.repo.Create(context.Background(), c); err != nil {
		e.t.Fatalf("create checkpoint: %v", err)
	}
	return c.ID
}

func (e *checkpointEnv) call(actorID, method, path, body string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler { // stand-in for RequireAuth
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyUserID, actorID)))
				})
			})
			e.auth(r)
			e.h.RegisterAdminRoutes(r)
		})
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
	return rec
}

func (e *checkpointEnv) reject(actorID, id string, want int) {
	e.t.Helper()
	res := e.call(actorID, http.MethodPost, "/admin/checkpoints/"+id, `{"action":"reject","reason":"bukti kurang"}`)
	if res.Code != want {
		e.t.Fatalf("reject: status=%d want %d body=%s", res.Code, want, res.Body)
	}
}

func (e *checkpointEnv) status(id string) domain.CheckpointStatus {
	e.t.Helper()
	c, err := e.repo.FindByID(context.Background(), id)
	if err != nil {
		e.t.Fatalf("find: %v", err)
	}
	return c.Status
}

func TestCheckpointRejectRequiresReason(t *testing.T) {
	e := newCheckpointEnv(t)
	id := e.pending(e.member, "2026-01-05")
	for _, body := range []string{`{"action":"reject"}`, `{"action":"reject","reason":"  "}`, `{"action":"approve"}`, `{}`} {
		if res := e.call(e.sup, http.MethodPost, "/admin/checkpoints/"+id, body); res.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status=%d body=%s", body, res.Code, res.Body)
		}
	}
	if got := e.status(id); got != domain.CheckpointPending {
		t.Fatalf("status=%s", got)
	}
	e.reject(e.sup, id, http.StatusOK)
	c, err := e.repo.FindByID(context.Background(), id)
	if err != nil || c.Status != domain.CheckpointRejected || c.DecidedBy != e.sup ||
		c.DecidedAt == nil || c.RejectionReason != "bukti kurang" || c.AttendanceID != "" {
		t.Fatalf("stored=%+v err=%v", c, err)
	}
}

func TestSupervisorCannotDecideOtherTeam(t *testing.T) {
	e := newCheckpointEnv(t)
	member := e.pending(e.member, "2026-01-05")
	orphan := e.pending(e.orphan, "2026-01-05")
	own := e.pending(e.otherSup, "2026-01-05") // supervisor without a manager

	list := func(actorID string) []string {
		res := e.call(actorID, http.MethodGet, "/admin/checkpoints?status=pending", "")
		var out struct {
			Data struct {
				Checkpoints []checkpointResponse `json:"checkpoints"`
			} `json:"data"`
		}
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &out) != nil {
			t.Fatalf("list: status=%d body=%s", res.Code, res.Body)
		}
		ids := []string{}
		for _, c := range out.Data.Checkpoints {
			if c.UserName == "" {
				t.Fatalf("queue row without user_name: %s", res.Body)
			}
			ids = append(ids, c.ID)
		}
		slices.Sort(ids)
		return ids
	}
	for actor, want := range map[string][]string{
		e.sup:      {member, orphan, own},
		e.otherSup: {orphan},
		e.hr:       {member, orphan, own},
	} {
		slices.Sort(want)
		if got := list(actor); !slices.Equal(got, want) {
			t.Fatalf("list for %s = %v, want %v", actor, got, want)
		}
	}

	e.reject(e.otherSup, member, http.StatusForbidden)
	e.reject(e.otherSup, own, http.StatusForbidden)  // never their own
	e.reject(e.member, orphan, http.StatusForbidden) // employees are not approvers
	for _, id := range []string{member, own, orphan} {
		if got := e.status(id); got != domain.CheckpointPending {
			t.Fatalf("status=%s", got)
		}
	}
	e.reject(e.otherSup, orphan, http.StatusOK) // no manager: any supervisor
	e.reject(e.hr, member, http.StatusOK)
}

func TestCheckpointDoubleDecision(t *testing.T) {
	e := newCheckpointEnv(t)
	id := e.pending(e.member, "2026-01-05")
	e.reject(e.sup, id, http.StatusOK)
	e.reject(e.sup, id, http.StatusConflict)
	e.reject(e.hr, id, http.StatusConflict)
	// The store itself refuses a second decision (concurrent requests).
	if err := e.repo.Reject(context.Background(), id, e.hr, "lagi", time.Now()); err == nil {
		t.Fatal("second store decision must fail")
	}
}
