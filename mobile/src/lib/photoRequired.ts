// Apakah server menolak absen karena foto wajib (mis. di luar radius)?
// Radius lokasi hanya diketahui server, jadi klien bereaksi atas penolakan ini.
// Teksnya harus sama dengan ErrPhotoRequired di backend (dijaga oleh tes).
export function isPhotoRequiredError(e: unknown): boolean {
  return e instanceof Error && e.message.includes('foto wajib untuk lokasi ini');
}

// Kewajiban foto yang bisa diketahui klien sebelum kirim, mengikuti photo_policy.
// Pada policy 'radius' (juga bila pengaturan gagal dimuat): wajib untuk lokasi
// 'field' (dinas lapangan) dan bila lokasi tidak dipilih (radius tidak
// diketahui). Luar radius hanya diketahui server, lihat isPhotoRequiredError.
export function isPhotoRequired(
  policy: string | undefined,
  location: { type?: string } | null,
): boolean {
  if (policy === 'always') return true;
  if (policy === 'off') return false;
  return location ? location.type === 'field' : true;
}
