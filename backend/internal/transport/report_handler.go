package transport

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sanusi/absen-kilat/backend/internal/service"
	"github.com/sanusi/absen-kilat/backend/pkg/httpx"
)

// ReportHandler menyajikan laporan cuti, lembur, dan ringkasan pegawai.
type ReportHandler struct {
	svc *service.EmployeeReportService
}

func NewReportHandler(svc *service.EmployeeReportService) *ReportHandler {
	return &ReportHandler{svc: svc}
}

func (h *ReportHandler) RegisterRoutes(r chi.Router) {
	r.Get("/admin/reports/leave", h.list(h.svc.Leave))
	r.Get("/admin/reports/leave/export", h.export("cuti", h.leaveTables))
	r.Get("/admin/reports/overtime", h.list(h.svc.Overtime))
	r.Get("/admin/reports/overtime/export", h.export("lembur", h.overtimeTables))
	r.Get("/admin/reports/users/{id}", h.employee)
	r.Get("/admin/reports/users/{id}/export", h.export("pegawai", h.employeeTables))
}

type listReport func(ctx context.Context, scope service.ReportScope, from, to string, maxDays int) (service.Table, error)

type tableSource func(r *http.Request, from, to string) ([]service.Table, error)

func (h *ReportHandler) list(report listReport) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		t, err := report(r.Context(), reportScope(r), q.Get("from"), q.Get("to"), service.MaxReportDays)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		body := listBody(r, "rows", t.Rows)
		body["columns"] = t.Columns
		httpx.WriteOK(w, body)
	}
}

func (h *ReportHandler) employee(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tables, err := h.svc.Employee(r.Context(), reportScope(r), chi.URLParam(r, "id"),
		q.Get("from"), q.Get("to"), service.MaxReportDays)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"sections": tables})
}

func (h *ReportHandler) leaveTables(r *http.Request, from, to string) ([]service.Table, error) {
	t, err := h.svc.Leave(r.Context(), reportScope(r), from, to, service.MaxExportDays)
	return []service.Table{t}, err
}

func (h *ReportHandler) overtimeTables(r *http.Request, from, to string) ([]service.Table, error) {
	t, err := h.svc.Overtime(r.Context(), reportScope(r), from, to, service.MaxExportDays)
	return []service.Table{t}, err
}

func (h *ReportHandler) employeeTables(r *http.Request, from, to string) ([]service.Table, error) {
	return h.svc.Employee(r.Context(), reportScope(r), chi.URLParam(r, "id"), from, to, service.MaxExportDays)
}

func (h *ReportHandler) export(name string, source tableSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		format := q.Get("format")
		if format == "" {
			format = "csv"
		}
		write, mime := service.WriteTablesCSV, "text/csv; charset=utf-8"
		switch format {
		case "csv":
		case "xlsx":
			write, mime = func(w io.Writer, t []service.Table) error { return service.WriteTablesXLSX(w, t) },
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		default:
			httpx.WriteHTTPError(w, httpx.ErrBadRequest)
			return
		}
		from, to := q.Get("from"), q.Get("to")
		tables, err := source(r, from, to)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var file bytes.Buffer
		if err := write(&file, tables); err != nil {
			slog.Error("reports: gagal membuat berkas ekspor", "error", err)
			httpx.WriteHTTPError(w, httpx.ErrInternal)
			return
		}
		// from/to sudah lolos validasi tanggal; name adalah konstanta.
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-`+from+`_`+to+`.`+format+`"`)
		if _, err := file.WriteTo(w); err != nil {
			slog.Error("reports: gagal mengirim berkas ekspor", "error", err)
		}
	}
}
