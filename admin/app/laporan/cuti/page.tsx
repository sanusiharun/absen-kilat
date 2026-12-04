"use client";

import RangeReport from "@/components/range-report";

export default function LaporanCutiPage() {
  return (
    <RangeReport
      title="Laporan Cuti"
      subtitle="Semua status pengajuan pada rentang tanggal"
      path="/admin/reports/leave"
      filename="cuti"
    />
  );
}
