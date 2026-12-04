// Cocokkan pilihan lokasi tersimpan dengan daftar aktif dari GET /locations.
// Hilang dari daftar: null (server akan menolak id itu). Masih ada: pakai
// nama/tipe terbaru, karena tipe menentukan kewajiban foto.
export function reconcileLocation<T extends { id: string }>(
  choice: { id: string } | null,
  active: T[],
): T | null {
  return active.find((l) => l.id === choice?.id) ?? null;
}
