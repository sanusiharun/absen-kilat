export const MAX_REPORT_DAYS = 31;

// Pilihan cepat tetap memakai ?days= (hari ini ditentukan server); rentang bebas memakai from/to.
export type ReportRange = { days: number } | { from: string; to: string };

export function reportQuery(range: ReportRange): string {
  return new URLSearchParams(
    "days" in range ? { days: String(range.days) } : { from: range.from, to: range.to },
  ).toString();
}

// Nilai <input type="date"> selalu YYYY-MM-DD; Date.parse membacanya sebagai UTC.
export function rangeDays(from: string, to: string): number {
  return (Date.parse(to) - Date.parse(from)) / 86_400_000 + 1;
}

/** Pesan kesalahan rentang, atau "" bila valid. */
export function rangeError(from: string, to: string): string {
  if (!from || !to) return "Isi tanggal mulai dan tanggal akhir.";
  if (to < from) return "Tanggal akhir tidak boleh sebelum tanggal mulai.";
  if (rangeDays(from, to) > MAX_REPORT_DAYS) return `Rentang maksimal ${MAX_REPORT_DAYS} hari.`;
  return "";
}
