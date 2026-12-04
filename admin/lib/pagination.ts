export const PAGE_SIZE = 10;

// Halaman dimulai dari 0. Daftar kosong tetap dihitung satu halaman.
export function pageCount(total: number): number {
  return Math.max(1, Math.ceil(total / PAGE_SIZE));
}

// Nomor di luar rentang dikoreksi ke halaman terdekat.
export function clampPage(page: number, total: number): number {
  return Math.min(Math.max(0, page), pageCount(total) - 1);
}

// Isian pengguna dimulai dari 1; null bila bukan bilangan bulat.
export function parsePage(input: string, total: number): number | null {
  const n = Number(input.trim() || NaN);
  return Number.isInteger(n) ? clampPage(n - 1, total) : null;
}
