// Aturan klien pengajuan checkpoint; cerminan CheckpointService.Request di backend.
export const CHECKPOINT_MAX_BACK_DAYS = 7;
export const CHECKPOINT_MIN_REASON = 10;

const TIME = /^([01]\d|2[0-3]):[0-5]\d$/;

function localDate(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

// Tanggal yang boleh diajukan: hari ini lalu mundur, terbaru dulu.
export function checkpointDates(now: Date): string[] {
  return Array.from({ length: CHECKPOINT_MAX_BACK_DAYS + 1 }, (_, i) =>
    localDate(new Date(now.getFullYear(), now.getMonth(), now.getDate() - i))
  );
}

export interface CheckpointForm {
  date: string;
  checkIn: string; // HH:MM
  checkOut: string; // HH:MM
  reason: string;
}

export function validateCheckpoint(f: CheckpointForm, now: Date): string | null {
  if (!checkpointDates(now).includes(f.date)) {
    return `Tanggal maksimal mundur ${CHECKPOINT_MAX_BACK_DAYS} hari dan tidak boleh di masa depan.`;
  }
  if (!TIME.test(f.checkIn)) return 'Jam masuk wajib diisi dengan format HH:MM.';
  if (!TIME.test(f.checkOut)) return 'Jam keluar wajib diisi dengan format HH:MM.';
  if (f.checkIn >= f.checkOut) return 'Jam keluar harus setelah jam masuk.';
  if ([...f.reason.trim()].length < CHECKPOINT_MIN_REASON) {
    return `Alasan minimal ${CHECKPOINT_MIN_REASON} karakter.`;
  }
  return null;
}

// Jam dibaca sebagai waktu lokal perangkat, dikirim sebagai RFC3339.
export function checkpointPayload(f: CheckpointForm) {
  const at = (time: string) => new Date(`${f.date}T${time}:00`).toISOString();
  return {
    date: f.date,
    check_in_at: at(f.checkIn),
    check_out_at: at(f.checkOut),
    reason: f.reason.trim(),
  };
}
