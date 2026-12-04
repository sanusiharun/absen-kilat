// Apakah server menolak absen karena foto wajib (mis. di luar radius)?
// Radius lokasi hanya diketahui server, jadi klien bereaksi atas penolakan ini.
// Teksnya harus sama dengan ErrPhotoRequired di backend (dijaga oleh tes).
export function isPhotoRequiredError(e: unknown): boolean {
  return e instanceof Error && e.message.includes('foto wajib untuk lokasi ini');
}
