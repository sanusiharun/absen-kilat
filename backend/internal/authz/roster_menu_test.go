package authz

import "testing"

// Menu roster adalah satu-satunya sumber kebenaran untuk permission roster
// (EPIC #60 S5 / tiket #65): view, create, delete (unassign baris penugasan).
func TestRegistry_HasRosterMenu(t *testing.T) {
	m, ok := MenuByKey("roster")
	if !ok {
		t.Fatal("menu roster belum terdaftar di registry")
	}
	if m.Href != "/roster" {
		t.Fatalf("href = %q, want /roster", m.Href)
	}
	if m.Scope != ScopeAll {
		t.Fatalf("scope = %q, want all", m.Scope)
	}
	want := map[Action]bool{ActionView: false, ActionCreate: false, ActionDelete: false}
	for _, a := range m.Actions {
		if _, ok := want[a]; !ok {
			t.Fatalf("aksi tak terduga %q pada menu roster", a)
		}
		want[a] = true
	}
	for a, seen := range want {
		if !seen {
			t.Fatalf("aksi %q belum ada di menu roster", a)
		}
	}
	for _, p := range []string{"menu.roster.view", "menu.roster.create", "menu.roster.delete"} {
		if !Known(p) {
			t.Fatalf("%q harus dikenali registry", p)
		}
	}
	if Known("menu.roster.update") {
		t.Fatal("menu.roster.update tidak boleh ada (tidak ada endpoint PATCH roster)")
	}
}

// Setiap route admin roster harus dipetakan ke permission yang tepat, karena
// middleware menolak route admin yang tidak terpetakan.
func TestRoutes_RosterEndpointsAreMapped(t *testing.T) {
	cases := []struct {
		method, pattern, want string
	}{
		{"GET", "/admin/roster", "menu.roster.view"},
		{"GET", "/admin/roster/options", "menu.roster.create"},
		{"POST", "/admin/roster", "menu.roster.create"},
		{"DELETE", "/admin/roster/{id}", "menu.roster.delete"},
	}
	for _, tc := range cases {
		got, ok := PermissionFor(tc.method, tc.pattern)
		if !ok {
			t.Fatalf("%s %s belum dipetakan", tc.method, tc.pattern)
		}
		if got != tc.want {
			t.Fatalf("%s %s = %q, want %q", tc.method, tc.pattern, got, tc.want)
		}
	}
	if _, ok := PermissionFor("PATCH", "/admin/roster/{id}"); ok {
		t.Fatal("tidak boleh ada rule PATCH untuk roster")
	}
}
