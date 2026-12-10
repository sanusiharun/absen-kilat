"use client";

import { Button } from "@/components/ui/button";
import { Input as ShadcnInput } from "@/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import BannerCard from "@/components/banner-card";
import { Card, ErrorBanner, Spinner } from "@/components/ui";
import { Select } from "@/components/fields";

type AppSettings = {
  work_start: string;
  work_end: string;
  absen_mode: "both" | "checkin_only";
  workdays: string[];
  photo_policy: "radius" | "always" | "off";
  late_grace_minutes: number;
  attendance_window_mode: "off" | "mark" | "block";
};

const DAYS: { value: string; label: string }[] = [
  { value: "mon", label: "Senin" },
  { value: "tue", label: "Selasa" },
  { value: "wed", label: "Rabu" },
  { value: "thu", label: "Kamis" },
  { value: "fri", label: "Jumat" },
  { value: "sat", label: "Sabtu" },
  { value: "sun", label: "Minggu" },
];

export default function PengaturanPage() {
  const router = useRouter();
  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const d = await api<{ settings: AppSettings }>("/admin/settings");
      setSettings(d.settings);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat pengaturan");
      if (err instanceof Error && err.message.includes("401")) {
        clearToken();
        router.replace("/login");
      }
    } finally {
      setLoading(false);
    }
  }, [router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    load();
  }, [load]);

  function toggleDay(day: string) {
    if (!settings) return;
    const has = settings.workdays.includes(day);
    setSettings({
      ...settings,
      workdays: has
        ? settings.workdays.filter((d) => d !== day)
        : [...settings.workdays, day],
    });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (!settings) return;
    setSaving(true);
    setError("");
    setSuccess("");
    try {
      const d = await api<{ settings: AppSettings }>("/admin/settings", {
        method: "PUT",
        body: JSON.stringify({
          work_start: settings.work_start,
          work_end: settings.work_end,
          absen_mode: settings.absen_mode,
          workdays: settings.workdays,
          photo_policy: settings.photo_policy,
          late_grace_minutes: settings.late_grace_minutes,
          attendance_window_mode: settings.attendance_window_mode,
        }),
      });
      setSettings(d.settings);
      setSuccess("Pengaturan berhasil disimpan");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan pengaturan");
    } finally {
      setSaving(false);
    }
  }

  const set = <K extends keyof AppSettings>(key: K, value: AppSettings[K]) => {
    if (settings) setSettings({ ...settings, [key]: value });
  };

  return (
    <AdminShell title="Pengaturan" subtitle="Atur jam kerja dan kebijakan absensi">
      <ErrorBanner message={error} />
      {success && (
        <div className="mb-6 rounded-xl border border-success/30 bg-success/10 px-4 py-3 text-sm font-medium text-success   ">
          {success}
        </div>
      )}

      {loading ? (
        <Card className="p-6">
          <Spinner />
        </Card>
      ) : !settings ? (
        <Card className="p-6 text-sm text-muted-foreground ">
          Pengaturan tidak tersedia.
        </Card>
      ) : (
        <form onSubmit={save} className="max-w-2xl space-y-6">
          {/* Jam kerja */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Jam Kerja</h2>
            <p className="mb-5 text-xs text-muted-foreground ">
              Jam mulai dan selesai kerja yang dipakai untuk penilaian keterlambatan.
            </p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="s-work-start" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Jam Mulai
                </label>
                <ShadcnInput
                  id="s-work-start"
                  type="time"
                  required
                  value={settings.work_start}
                  onChange={(e) => set("work_start", e.target.value)}
                />
              </div>
              <div>
                <label htmlFor="s-work-end" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Jam Selesai
                </label>
                <ShadcnInput
                  id="s-work-end"
                  type="time"
                  required
                  value={settings.work_end}
                  onChange={(e) => set("work_end", e.target.value)}
                />
              </div>
            </div>
          </Card>

          {/* Jendela absensi */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Jendela Absensi</h2>
            <p className="mb-5 text-xs text-muted-foreground ">
              Berlaku untuk karyawan tanpa shift; karyawan ber-shift mengikuti jam shift.
            </p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div>
                <label htmlFor="s-window-mode" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Mode Jendela
                </label>
                <Select
                  id="s-window-mode"
                  value={settings.attendance_window_mode}
                  onChange={(e) => set("attendance_window_mode", e.target.value as AppSettings["attendance_window_mode"])}
                >
                  <option value="off">Off</option>
                  <option value="mark">Mark (tandai)</option>
                  <option value="block">Block (tolak di luar jendela)</option>
                </Select>
              </div>
              <div>
                <label htmlFor="s-late-grace" className="mb-1.5 block text-sm font-medium text-foreground ">
                  Toleransi Telat (menit)
                </label>
                <ShadcnInput
                  id="s-late-grace"
                  type="number"
                  required
                  min={0}
                  max={1439}
                  value={Number.isNaN(settings.late_grace_minutes) ? "" : settings.late_grace_minutes}
                  onChange={(e) => set("late_grace_minutes", e.target.valueAsNumber)}
                />
              </div>
            </div>
            <ul className="mt-4 list-disc space-y-1 pl-4 text-xs text-muted-foreground ">
              <li><strong>Off</strong>: pulang sebelum Jam Selesai tidak ditandai.</li>
              <li><strong>Mark</strong>: absen tetap diterima; pulang sebelum Jam Selesai pada hari kerja ditandai pulang awal.</li>
              <li><strong>Block</strong>: absen masuk di luar Jam Mulai dikurangi toleransi s/d Jam Selesai akan ditolak; checkpoint menjadi jalur resminya. Absen pulang tidak pernah ditolak. Karyawan ber-shift belum tercakup aturan ini.</li>
              <li><strong>Toleransi telat</strong>: absen masuk pada hari kerja dihitung telat setelah Jam Mulai ditambah toleransi, apa pun modenya.</li>
            </ul>
          </Card>

          {/* Mode absensi */}
          <Card className="p-6">
            <h2 id="s-absen-mode-heading" className="font-semibold text-foreground ">Mode Absensi</h2>
            <p id="s-absen-mode-description" className="mb-4 text-xs text-muted-foreground ">
              Apakah karyawan wajib absen masuk dan pulang, atau cukup absen masuk saja.
            </p>
            <RadioGroup
              name="absen_mode"
              value={settings.absen_mode}
              onValueChange={(value) => {
                if (value === "both" || value === "checkin_only") set("absen_mode", value);
              }}
              aria-labelledby="s-absen-mode-heading"
              aria-describedby="s-absen-mode-description"
              className="space-y-3"
            >
              <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-border p-4 transition-colors has-checked:border-primary/30 has-checked:bg-accent/60   ">
                <RadioGroupItem value="both" className="mt-0.5" />
                <span>
                  <span className="block text-sm font-semibold text-foreground ">Datang + Pulang</span>
                  <span className="block text-xs text-muted-foreground ">
                    Karyawan absen saat masuk dan saat pulang kerja.
                  </span>
                </span>
              </label>
              <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-border p-4 transition-colors has-checked:border-primary/30 has-checked:bg-accent/60   ">
                <RadioGroupItem value="checkin_only" className="mt-0.5" />
                <span>
                  <span className="block text-sm font-semibold text-foreground ">Datang Saja</span>
                  <span className="block text-xs text-muted-foreground ">
                    Cukup satu absensi saat datang, tanpa absen pulang.
                  </span>
                </span>
              </label>
            </RadioGroup>
          </Card>

          {/* Hari kerja */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Hari Kerja</h2>
            <p className="mb-4 text-xs text-muted-foreground ">
              Hari dalam seminggu yang dihitung sebagai hari kerja.
            </p>
            <div className="flex flex-wrap gap-2">
              {DAYS.map((d) => {
                const on = settings.workdays.includes(d.value);
                return (
                  <Button variant="outline"
                    key={d.value}
                    type="button"
                    onClick={() => toggleDay(d.value)}
                    className={`rounded-full px-4 py-2 text-sm font-semibold transition-colors ${
                      on
                        ? "bg-primary text-white shadow-sm"
                        : "border border-border text-muted-foreground hover:bg-muted   "
                    }`}
                  >
                    {d.label}
                  </Button>
                );
              })}
            </div>
          </Card>

          {/* Kebijakan foto */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Kebijakan Foto</h2>
            <p className="mb-4 text-xs text-muted-foreground ">
              Kapan foto wajib diambil saat absensi.
            </p>
            <div className="max-w-xs">
              <Select
                value={settings.photo_policy}
                onChange={(e) => set("photo_policy", e.target.value as AppSettings["photo_policy"])}
                options={[
                  { value: "radius", label: "Sesuai radius lokasi" },
                  { value: "always", label: "Selalu wajib foto" },
                  { value: "off", label: "Tanpa foto" },
                ]}
              />
            </div>
          </Card>

          <div className="flex justify-end gap-2">
            <Button
              type="submit"
              disabled={saving}
              className="rounded-lg bg-primary px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {saving ? "Menyimpan..." : "Simpan Pengaturan"}
            </Button>
          </div>
        </form>
      )}

      <BannerCard />
    </AdminShell>
  );
}
