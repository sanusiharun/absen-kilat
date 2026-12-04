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
