package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sanusi/absen-kilat/backend/internal/domain"
	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// ---- fakes ---------------------------------------------------------------

type fakeRosterStore struct {
	shifts      map[string]domain.Shift
	assignments []domain.ShiftAssignment
	nextID      int
	createErr   error
	deleteErr   error
}

func (f *fakeRosterStore) RosterOptions(context.Context) (domain.RosterOptions, error) {
	return domain.RosterOptions{}, nil
}

func (f *fakeRosterStore) FindShiftByID(_ context.Context, id string) (*domain.Shift, error) {
	s, ok := f.shifts[id]
	if !ok {
		return nil, domain.ErrShiftNotFound
	}
	return &s, nil
}

func (f *fakeRosterStore) CreateAssignments(_ context.Context, assignments []domain.ShiftAssignment) error {
	if f.createErr != nil {
		return f.createErr
	}
	for i := range assignments {
		f.nextID++
		assignments[i].ID = "assign-" + string(rune('0'+f.nextID))
	}
	f.assignments = append(f.assignments, assignments...)
	return nil
}

func (f *fakeRosterStore) ListAssignments(_ context.Context, shiftID, userID, from, to string) ([]domain.RosterEntry, error) {
	var out []domain.RosterEntry
	for _, a := range f.assignments {
		if shiftID != "" && a.ShiftID != shiftID {
			continue
		}
		if userID != "" && a.UserID != userID {
			continue
		}
		out = append(out, domain.RosterEntry{ShiftAssignment: a})
	}
	return out, nil
}

func (f *fakeRosterStore) DeleteAssignmentAt(_ context.Context, id string, _ time.Time) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for i, a := range f.assignments {
		if a.ID == id {
			f.assignments = append(f.assignments[:i], f.assignments[i+1:]...)
			return nil
		}
	}
	return domain.ErrAssignmentNotFound
}

func newRosterServiceForTest() (*RosterService, *fakeRosterStore) {
	store := &fakeRosterStore{shifts: map[string]domain.Shift{
		"shift-1": {ID: "shift-1", Code: "PAGI", Active: true},
	}}
	users := &fakeUserLookup{users: map[string]domain.User{
		"user-1": {ID: "user-1", Name: "Budi"},
		"user-2": {ID: "user-2", Name: "Sari"},
	}}
	return NewRosterService(store, users), store
}

// ---- AssignRoster ----------------------------------------------------------

// R1: satu shift + rentang tanggal + beberapa user menghasilkan satu baris
// penugasan per user (bulk).
func TestRosterService_AssignRosterCreatesOnePerUser(t *testing.T) {
	svc, store := newRosterServiceForTest()
	out, err := svc.AssignRoster(context.Background(), RosterInput{
		ShiftID: "shift-1", UserIDs: []string{"user-1", "user-2"},
		StartDate: "2026-12-01", EndDate: "2026-12-31",
	})
	if err != nil {
		t.Fatalf("AssignRoster: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("jumlah penugasan = %d, want 2", len(out))
	}
	if len(store.assignments) != 2 {
		t.Fatalf("tersimpan di store = %d, want 2", len(store.assignments))
	}
	for _, a := range out {
		if a.StartDate != "2026-12-01" || a.EndDate != "2026-12-31" || a.ShiftID != "shift-1" {
			t.Fatalf("penugasan tidak sesuai input: %+v", a)
		}
	}
}

// R2: shift_id yang tidak ada = 404, tanpa menulis baris apapun.
func TestRosterService_AssignRosterShiftNotFound(t *testing.T) {
	svc, store := newRosterServiceForTest()
	_, err := svc.AssignRoster(context.Background(), RosterInput{
		ShiftID: "shift-404", UserIDs: []string{"user-1"},
		StartDate: "2026-12-01", EndDate: "2026-12-31",
	})
	if !pkgerrors.IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
	if len(store.assignments) != 0 {
		t.Fatal("tidak boleh ada baris tersimpan saat shift tidak ditemukan")
	}
}

// R3: salah satu user_id tidak ditemukan membatalkan SELURUH batch (validasi
// semua user dulu sebelum menulis apapun), bukan sebagian tersimpan.
func TestRosterService_AssignRosterUnknownUserRejectsWholeBatch(t *testing.T) {
	svc, store := newRosterServiceForTest()
	_, err := svc.AssignRoster(context.Background(), RosterInput{
		ShiftID: "shift-1", UserIDs: []string{"user-1", "user-404"},
		StartDate: "2026-12-01", EndDate: "2026-12-31",
	})
	if !pkgerrors.IsValidation(err) {
		t.Fatalf("err = %v, want validation error untuk user tidak ditemukan", err)
	}
	if len(store.assignments) != 0 {
		t.Fatal("batch harus ditolak seluruhnya, tidak ada baris tersisa")
	}
}

// R4: shift_id kosong, user_ids kosong, dan tanggal kosong/terbalik ditolak validasi.
func TestRosterService_AssignRosterValidation(t *testing.T) {
	cases := []struct {
		name  string
		input RosterInput
	}{
		{"shift_id kosong", RosterInput{UserIDs: []string{"user-1"}, StartDate: "2026-12-01", EndDate: "2026-12-05"}},
		{"user_ids kosong", RosterInput{ShiftID: "shift-1", StartDate: "2026-12-01", EndDate: "2026-12-05"}},
		{"user_ids hanya spasi", RosterInput{ShiftID: "shift-1", UserIDs: []string{"  "}, StartDate: "2026-12-01", EndDate: "2026-12-05"}},
		{"start_date kosong", RosterInput{ShiftID: "shift-1", UserIDs: []string{"user-1"}, EndDate: "2026-12-05"}},
		{"end_date kosong", RosterInput{ShiftID: "shift-1", UserIDs: []string{"user-1"}, StartDate: "2026-12-01"}},
		{"rentang terbalik", RosterInput{ShiftID: "shift-1", UserIDs: []string{"user-1"}, StartDate: "2026-12-10", EndDate: "2026-12-01"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newRosterServiceForTest()
			_, err := svc.AssignRoster(context.Background(), tc.input)
			if !pkgerrors.IsValidation(err) {
				t.Fatalf("err = %v, want validation error", err)
			}
			if len(store.assignments) != 0 {
				t.Fatal("tidak boleh ada baris tersimpan saat validasi gagal")
			}
		})
	}
}

// R5: user_id yang diulang pada satu request hanya menghasilkan satu baris.
func TestRosterService_AssignRosterDedupesUserIDs(t *testing.T) {
	svc, store := newRosterServiceForTest()
	out, err := svc.AssignRoster(context.Background(), RosterInput{
		ShiftID: "shift-1", UserIDs: []string{"user-1", "user-1", " user-1 "},
		StartDate: "2026-12-01", EndDate: "2026-12-05",
	})
	if err != nil {
		t.Fatalf("AssignRoster: %v", err)
	}
	if len(out) != 1 || len(store.assignments) != 1 {
		t.Fatalf("user_id duplikat harus dedupe jadi 1 baris, dapat %d", len(out))
	}
}

// ---- ListRoster / DeleteRoster --------------------------------------------

// R6: ListRoster meneruskan filter ke store apa adanya.
func TestRosterService_ListRosterFiltersByShift(t *testing.T) {
	svc, _ := newRosterServiceForTest()
	ctx := context.Background()
	if _, err := svc.AssignRoster(ctx, RosterInput{ShiftID: "shift-1", UserIDs: []string{"user-1"}, StartDate: "2026-12-01", EndDate: "2026-12-05"}); err != nil {
		t.Fatalf("AssignRoster: %v", err)
	}
	list, err := svc.ListRoster(ctx, "shift-1", "", "", "")
	if err != nil {
		t.Fatalf("ListRoster: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("jumlah roster = %d, want 1", len(list))
	}
}

// R7: DeleteRoster memetakan ErrAssignmentNotFound ke 404 aplikasi.
func TestRosterService_DeleteRosterMapsNotFound(t *testing.T) {
	svc, _ := newRosterServiceForTest()
	err := svc.DeleteRoster(context.Background(), "assign-404")
	if !pkgerrors.IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}

// R8: error store yang bukan domain error diteruskan apa adanya.
func TestRosterService_PropagatesUnexpectedStoreError(t *testing.T) {
	boom := errors.New("disk penuh")
	store := &fakeRosterStore{shifts: map[string]domain.Shift{"shift-1": {ID: "shift-1", Active: true}}, createErr: boom}
	svc := NewRosterService(store, &fakeUserLookup{users: map[string]domain.User{"user-1": {ID: "user-1"}}})
	_, err := svc.AssignRoster(context.Background(), RosterInput{
		ShiftID: "shift-1", UserIDs: []string{"user-1"}, StartDate: "2026-12-01", EndDate: "2026-12-05",
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}
