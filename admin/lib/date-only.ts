/* Tanggal tanpa jam (YYYY-MM-DD) <-> Date lokal. Tidak lewat UTC, jadi hari
 * tidak bergeser di zona waktu mana pun. */

export function parseDateOnly(value: string | undefined): Date | undefined {
  const m = value ? /^(\d{4})-(\d{2})-(\d{2})$/.exec(value) : null;
  if (!m) return undefined;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(y, mo - 1, d);
  // Tolak tanggal yang "meluap" (mis. 2025-02-29 menjadi 1 Maret).
  if (date.getFullYear() !== y || date.getMonth() !== mo - 1 || date.getDate() !== d) return undefined;
  return date;
}

export function formatDateOnly(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}
