"use client";

import { useParams } from "next/navigation";
import RangeReport from "@/components/range-report";

export default function RingkasanPegawaiPage() {
  const { id } = useParams<{ id: string }>();
  return (
    <RangeReport
      title="Ringkasan Pegawai"
      subtitle="Profil, absensi, keterlambatan, cuti, lembur, dan jadwal"
      path={`/admin/reports/users/${encodeURIComponent(id)}`}
      filename="pegawai"
    />
  );
}
