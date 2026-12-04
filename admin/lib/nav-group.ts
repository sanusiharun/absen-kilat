// Pengelompokan menu hanya urusan tampilan: input sudah disaring oleh
// GET /me/permissions, jadi fungsi ini tidak menambah atau membuka akses apa pun.

type Item = { key: string; label: string };

export type NavEntry<T> = { item: T } | { group: string; children: T[] };

// Approval (persetujuan absensi) ditampilkan sebagai submenu Absensi. Induk
// "Absensi" hanya judul grup; submenu berisi menu yang diizinkan saja.
export function groupAttendance<T extends Item>(menus: readonly T[]): NavEntry<T>[] {
  if (!menus.some((m) => m.key === "approval")) return menus.map((item) => ({ item }));

  const children = ["absensi", "approval"].flatMap((key) =>
    menus
      .filter((m) => m.key === key)
      .map((m) => (key === "absensi" ? { ...m, label: "Riwayat" } : m)),
  );
  const anchor = menus.some((m) => m.key === "absensi") ? "absensi" : "approval";

  return menus.flatMap((m): NavEntry<T>[] => {
    if (m.key === anchor) return [{ group: "Absensi", children }];
    return m.key === "absensi" || m.key === "approval" ? [] : [{ item: m }];
  });
}

const SCHEDULE_LABELS: Record<string, string> = { shift: "Master Shift", roster: "Roster Pegawai" };

// Shift dan Roster tampil sebagai satu grup "Jadwal Kerja" di posisi menu
// pertama yang diizinkan; Master Shift selalu di atas karena dikerjakan dulu.
export function groupSchedule<T extends Item>(entries: readonly NavEntry<T>[]): NavEntry<T>[] {
  const children = Object.entries(SCHEDULE_LABELS).flatMap(([key, label]) =>
    entries.flatMap((e) => ("item" in e && e.item.key === key ? [{ ...e.item, label }] : [])),
  );
  if (children.length === 0) return [...entries];
  const anchor = entries.findIndex((e) => "item" in e && e.item.key in SCHEDULE_LABELS);
  return entries.flatMap((e, i): NavEntry<T>[] => {
    if (i === anchor) return [{ group: "Jadwal Kerja", children }];
    return "item" in e && e.item.key in SCHEDULE_LABELS ? [] : [e];
  });
}
