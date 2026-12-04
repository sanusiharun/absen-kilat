package service

import (
	"fmt"
	"time"

	pkgerrors "github.com/sanusi/absen-kilat/backend/pkg/errors"
)

// MaxReportDays adalah panjang maksimum rentang from/to (inklusif) pada
// endpoint laporan di layar. Ekspor memakai batasnya sendiri (MaxExportDays).
const MaxReportDays = 31

// ReportPeriod adalah jendela Days hari kalender yang berakhir pada To
// (inklusif). To kosong berarti hari ini.
type ReportPeriod struct {
	Days int
	To   time.Time
}

// bounds mengembalikan hari pertama (pukul 00:00 di loc) dan jumlah hari.
func (p ReportPeriod) bounds(loc *time.Location, defaultDays int) (time.Time, int) {
	days, to := p.Days, p.To
	if days <= 0 {
		days = defaultDays
	}
	if to.IsZero() {
		to = time.Now()
	}
	y, m, d := to.In(loc).Date()
	return time.Date(y, m, d-days+1, 0, 0, 0, 0, loc), days
}

// ParseReportPeriod memvalidasi rentang from/to laporan. Tanggal akhir setelah
// hari ini ditolak karena hari yang belum terjadi akan terhitung tidak hadir.
func ParseReportPeriod(fromRaw, toRaw string, loc *time.Location, now time.Time) (ReportPeriod, error) {
	from, to, err := parseDateRange(fromRaw, toRaw, loc)
	if err != nil {
		return ReportPeriod{}, err
	}
	days := inclusiveDays(from, to)
	if days > MaxReportDays {
		return ReportPeriod{}, pkgerrors.Validation("range",
			fmt.Sprintf("rentang maksimum %d hari, diminta %d", MaxReportDays, days))
	}
	if to.After(now) {
		return ReportPeriod{}, pkgerrors.Validation("to", "tanggal akhir tidak boleh setelah hari ini")
	}
	return ReportPeriod{Days: days, To: to}, nil
}
