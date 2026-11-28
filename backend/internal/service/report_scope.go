package service

import "github.com/sanusi/absen-kilat/backend/internal/domain"

// ReportScope adalah cakupan data laporan yang boleh dibaca pemanggil.
//
// Registry authz mendeklarasikan menu `laporan` (dan `absensi`) ber-scope
// ScopeTeam, tetapi sebelum ini metadata itu tidak pernah ditegakkan di jalur
// query: setiap pemegang izin `menu.laporan.view` menerima data seluruh
// perusahaan. Scope ini menutup celah itu di boundary query, bukan dengan
// memfilter hasil setelah diambil.
//
// Definisi tim TIDAK dibuat baru: mengikuti preseden antrean approval
// (AdminService.Approvals / DecideApproval), yaitu users.manager_id.
type ReportScope struct {
	// ManagerID non-nil berarti query dibatasi ke baris milik pengguna dengan
	// users.manager_id = *ManagerID. Nil berarti seluruh perusahaan.
	ManagerID *string
}

// CompanyScope adalah cakupan penuh (super_admin dan hr).
func CompanyScope() ReportScope { return ReportScope{} }

// TeamScope membatasi laporan ke bawahan langsung managerID. Supervisor tanpa
// bawahan mendapat cakupan kosong (nol baris) — perilaku paling konservatif:
// yang terlihat hanyalah data timnya, dan timnya kosong.
func TeamScope(managerID string) ReportScope {
	if managerID == "" {
		return ReportScope{}
	}
	id := managerID
	return ReportScope{ManagerID: &id}
}

// ScopeForActor memetakan role pemanggil ke cakupan laporan. Hanya supervisor
// yang dibatasi ke timnya; super_admin dan hr tetap melihat seluruh perusahaan
// sebagaimana dinyatakan brief koreksi reporting.
func ScopeForActor(role domain.UserRole, actorID string) ReportScope {
	if role == domain.RoleSupervisor {
		return TeamScope(actorID)
	}
	return CompanyScope()
}

// managerIDValue mengembalikan nilai filter manager ("" = tanpa filter).
func (s ReportScope) managerIDValue() string {
	if s.ManagerID == nil {
		return ""
	}
	return *s.ManagerID
}
