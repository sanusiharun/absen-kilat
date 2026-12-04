package service

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/db"
	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

func TestQrOneActiveTokenPerLocation(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, filepath.Join(t.TempDir(), "qr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	users, locations, tokens := repo.NewUserRepository(pool), repo.NewLocationRepository(pool), repo.NewQrTokenRepository(pool)
	admin := addUser(t, users, "admin@test.dev", domain.RoleSuperAdmin)
	loc := &domain.Location{Name: "HQ", Type: "office", RadiusM: 100, Active: true}
	if err := locations.Create(ctx, loc); err != nil {
		t.Fatal(err)
	}
	svc := NewQrService(tokens, locations, users, repo.NewAttendanceRepository(pool))

	// Concurrent requests: exactly one wins, the rest get a conflict.
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = svc.Generate(ctx, loc.ID, admin.ID)
		}()
	}
	wg.Wait()
	created := 0
	for _, err := range errs {
		if err == nil {
			created++
		} else if !pkgerrors.IsConflict(err) {
			t.Fatalf("expected conflict, got %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("created %d active tokens, want 1", created)
	}

	// Revoke frees the location.
	list, err := svc.ListTokens(ctx)
	if err != nil || len(list) != 1 || PageURL(list[0]) != qrPageBaseURL+list[0].Token {
		t.Fatalf("list: %+v, err=%v", list, err)
	}
	if err := svc.Revoke(ctx, list[0].ID); err != nil {
		t.Fatal(err)
	}
	second, _, err := svc.Generate(ctx, loc.ID, admin.ID)
	if err != nil {
		t.Fatalf("generate after revoke: %v", err)
	}
	if err := svc.Revoke(ctx, second.ID); err != nil {
		t.Fatal(err)
	}

	// An expired token does not block; an unexpired one does.
	add := func(token string, exp time.Duration) error {
		at := time.Now().Add(exp)
		return tokens.Create(ctx, &domain.QrToken{LocationID: loc.ID, Token: token, Active: true, ExpiresAt: &at, CreatedBy: admin.ID})
	}
	if err := add("expired", -time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := add("future", time.Hour); err != nil {
		t.Fatalf("generate after expiry: %v", err)
	}
	if _, _, err := svc.Generate(ctx, loc.ID, admin.ID); !pkgerrors.IsConflict(err) {
		t.Fatalf("expected conflict while unexpired token exists, got %v", err)
	}

	// Revoked and expired tokens get no URL.
	list, err = svc.ListTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if got := PageURL(v) != ""; got != (v.Token == "future") {
			t.Fatalf("PageURL(%+v) present=%v", v, got)
		}
	}
}
