package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	"github.com/sanusi/absen-kilat/backend/internal/repo"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// seedAttendance membuat n baris kehadiran pada hari yang sama (detik ke-i),
// semuanya di dalam satu hari sehingga cocok dengan ekspor satu hari.
func seedAttendance(t *testing.T, ar *repo.AttendanceRepository, userID string, day time.Time, n int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < n; i++ {
		att := &domain.Attendance{
			UserID:     userID,
			Type:       domain.AttendanceCheckIn,
			Status:     domain.StatusOnTime,
			OccurredAt: day.Add(time.Duration(i) * time.Second),
		}
		if err := ar.Create(ctx, att); err != nil {
			t.Fatalf("seedAttendance %d: %v", i, err)
		}
	}
}

// E1: ekspor melewati batas 500 baris tanpa pemotongan diam-diam.
// Sebelum perbaikan, klien menerima 200 + CSV dengan tepat 500 baris.
func TestExportAttendance_PaginatesBeyond500Rows(t *testing.T) {
	ctx := context.Background()
	svc, ur, ar := newAdminTestEnv(t)
	loc := time.UTC

	u := addUser(t, ur, "paginate@test.dev", domain.RoleEmployee)
	day := time.Date(2026, 5, 4, 8, 0, 0, 0, time.UTC)
	const want = 620
	seedAttendance(t, ar, u.ID, day, want)

	from := day.Format("2006-01-02")
	rows, err := svc.ExportAttendance(ctx, CompanyScope(), loc, from, from)
	if err != nil {
		t.Fatalf("ExportAttendance: %v", err)
	}
	if len(rows) != want {
		t.Fatalf("baris CSV = %d, want %d (paginasi gagal / terpotong)", len(rows), want)
	}

	// Pembanding independen: hitung langsung dari DB dengan rentang yang sama.
	_, total, err := ar.ListAdmin(ctx, repo.AdminAttendanceFilter{
		From:  day.Truncate(24 * time.Hour),
		To:    day.Truncate(24 * time.Hour).Add(24 * time.Hour),
		Limit: 1,
	})
	if err != nil {
		t.Fatalf("ListAdmin pembanding: %v", err)
	}
	if total != want {
		t.Fatalf("jumlah DB = %d, want %d", total, want)
	}

	// Tidak boleh ada baris ganda: setiap tanggal+NIP unik di sini, jadi hitung
	// keunikan memakai kombinasi tanggal+status sebagai pemeriksaan kasar isi.
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Date+"|"+r.Email+"|"+r.Status] = true
	}
	if len(seen) != 1 {
		t.Fatalf("data uji seharusnya identik per pengguna, dapat %d varian", len(seen))
	}
}

// E1b: paginasi memakai keyset cursor (occurred_at, id), bukan OFFSET, jadi
// baris yang dihapus setelah flush halaman pertama tidak membuat baris lain
// "bergeser" melewati batas dan terlewat. Sebelum perbaikan, menghapus satu
// baris dari halaman pertama membuat baris pertama dari halaman kedua
// (indeks 500 sebelum hapus) terlewat karena OFFSET=500 dihitung ulang dari
// nol pada tabel yang sudah menyusut.
func TestExportAttendance_StableUnderMutationBetweenPages(t *testing.T) {
	ctx := context.Background()
	svc, ur, ar, pool := newAdminTestEnvFull(t)
	loc := time.UTC

	u := addUser(t, ur, "mutate@test.dev", domain.RoleEmployee)
	day := time.Date(2026, 5, 6, 8, 0, 0, 0, time.UTC)
	const want = 620
	ids := make([]string, want)
	for i := 0; i < want; i++ {
		att := &domain.Attendance{
			UserID: u.ID, Type: domain.AttendanceCheckIn, Status: domain.StatusOnTime,
			OccurredAt: day.Add(time.Duration(i) * time.Second),
			// Device encodes creation order so a lost row is identifiable: i=0
			// is oldest / last in the DESC export order, i=619 is newest / first.
			Device: fmt.Sprintf("row-%d", i),
		}
		if err := ar.Create(ctx, att); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		ids[i] = att.ID
	}

	// The row that a stale-OFFSET bug would skip is the first row of what
	// should be page two: index 500 in the DESC export order == i=119
	// (619-500). Deleting an already-delivered page-one row (any i >= 120)
	// after the first flush shifts the table out from under a bare OFFSET.
	deletedPageOneID := ids[619]
	pages := 0
	seenDevices := map[string]bool{}
	err := svc.ForEachAttendanceExportPage(ctx, CompanyScope(), loc,
		day.Format("2006-01-02"), day.Format("2006-01-02"), func(page []ExportRow) error {
			pages++
			for _, r := range page {
				seenDevices[r.Device] = true
			}
			if pages == 1 {
				if _, err := pool.ExecContext(ctx, "DELETE FROM attendances WHERE id = ?", deletedPageOneID); err != nil {
					t.Fatalf("delete between pages: %v", err)
				}
			}
			return nil
		})
	if err != nil {
		t.Fatalf("ForEachAttendanceExportPage: %v", err)
	}
	if pages != 2 {
		t.Fatalf("pages = %d, want 2", pages)
	}
	if !seenDevices["row-119"] {
		t.Fatalf("row-119 (first row of page two) terlewat — paginasi tidak stabil terhadap penghapusan antar-halaman")
	}
	if len(seenDevices) != want {
		t.Fatalf("baris unik terkumpul = %d, want %d", len(seenDevices), want)
	}
}

// E2: di atas plafon keamanan, permintaan DITOLAK eksplisit (bukan CSV parsial).
func TestExportAttendance_RejectsAboveRowCeiling(t *testing.T) {
	ctx := context.Background()
	svc, ur, ar := newAdminTestEnv(t)
	loc := time.UTC

	u := addUser(t, ur, "ceiling@test.dev", domain.RoleEmployee)
	day := time.Date(2026, 5, 5, 8, 0, 0, 0, time.UTC)
	seedAttendance(t, ar, u.ID, day, 12)

	prev := MaxExportRows
	MaxExportRows = 10
	t.Cleanup(func() { MaxExportRows = prev })

	from := day.Format("2006-01-02")
	rows, err := svc.ExportAttendance(ctx, CompanyScope(), loc, from, from)
	if rows != nil {
		t.Fatalf("tidak boleh ada baris dikembalikan saat melewati plafon, dapat %d", len(rows))
	}
	if !pkgerrors.IsValidation(err) {
		t.Fatalf("err = %v, want validation error", err)
	}
	if !strings.Contains(err.Error(), "12") {
		t.Fatalf("pesan harus menyebut jumlah baris sebenarnya: %v", err)
	}
}

// E3: CSV formula injection dinetralkan; nilai normal tidak berubah.
func TestWriteAttendanceCSV_NeutralisesFormulaInjection(t *testing.T) {
	rows := []ExportRow{{
		Date: "2026-11-01", Name: `=HYPERLINK("http://evil","klik")`,
		Email: "plus@test.dev", Type: "+cmd", Status: "-2+3",
		ApprovalStatus: "@SUM(A1:A9)", Source: "app",
		Device: "Android", IPAddress: "10.0.0.1", DistanceM: "12",
	}}
	var buf bytes.Buffer
	if err := WriteAttendanceCSV(&buf, rows); err != nil {
		t.Fatalf("WriteAttendanceCSV: %v", err)
	}
	recs, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("CSV tidak valid: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("harus 2 baris, dapat %d", len(recs))
	}
	got := recs[1]
	for i, want := range map[int]string{
		2: "'=HYPERLINK(\"http://evil\",\"klik\")", // nama
		4: "'+cmd",                                 // tipe
		5: "'-2+3",                                 // status
		6: "'@SUM(A1:A9)",                          // approval_status
	} {
		if got[i] != want {
			t.Fatalf("kolom %d = %q, want %q", i, got[i], want)
		}
	}
	// Nilai tanpa karakter pemicu tidak boleh diubah.
	if got[3] != "plus@test.dev" || got[7] != "app" || got[10] != "12" {
		t.Fatalf("nilai normal berubah: %v", got)
	}
}
