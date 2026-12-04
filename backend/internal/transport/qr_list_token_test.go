package transport

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
)

type fakeQrList struct{ qrService }

func (fakeQrList) ListTokens(context.Context) ([]domain.QrTokenView, error) {
	past := time.Now().Add(-time.Hour)
	mk := func(token string, active bool, exp *time.Time) domain.QrTokenView {
		var v domain.QrTokenView
		v.Token, v.Active, v.ExpiresAt = token, active, exp
		return v
	}
	return []domain.QrTokenView{mk("live-token", true, nil), mk("revoked-token", false, nil), mk("expired-token", true, &past)}, nil
}

func TestQrListOnlyExposesUsableTokens(t *testing.T) {
	rec := httptest.NewRecorder()
	NewQrHandler(fakeQrList{}, nil).list(rec, httptest.NewRequest("GET", "/admin/qr", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "live-token") {
		t.Fatalf("active token missing: %s", body)
	}
	for _, secret := range []string{"revoked-token", "expired-token"} {
		if strings.Contains(body, secret) {
			t.Fatalf("%s leaked: %s", secret, body)
		}
	}
}
