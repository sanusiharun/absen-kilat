"use client";

import RangeReport from "@/components/range-report";

export default function LaporanLemburPage() {
  return (
    <RangeReport
      title="Laporan Lembur"
      subtitle="Semua status pengajuan pada rentang tanggal"
      path="/admin/reports/overtime"
      filename="lembur"
    />
  );
}
