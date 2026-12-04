/* Masa berlaku pengajuan cuti terhadap tanggal hari ini (zona waktu browser). */

export type LeavePeriod = "upcoming" | "ongoing" | "past";

/* start dan end berformat YYYY-MM-DD, sehingga cukup dibandingkan sebagai string. */
export function leavePeriod(start: string, end: string, now: Date = new Date()): LeavePeriod {
  const pad = (n: number) => String(n).padStart(2, "0");
  const today = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
  if (start > today) return "upcoming";
  if (end < today) return "past";
  return "ongoing";
}
