"use client";

import { Field, FieldContent, FieldDescription, FieldLabel, FieldTitle } from "@/components/ui/field";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Button } from "@/components/ui/button";
import { Input as ShadcnInput } from "@/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import BannerCard from "@/components/banner-card";
import { Card, ErrorBanner, Spinner } from "@/components/ui";
import { Select, TimeInput } from "@/components/fields";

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
              <Field>
                <FieldLabel htmlFor="s-work-start">
                  Jam Mulai
                </FieldLabel>
                <TimeInput
                  id="s-work-start"
                  required
                  value={settings.work_start}
                  onValueChange={(v) => set("work_start", v)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="s-work-end">
                  Jam Selesai
                </FieldLabel>
                <TimeInput
                  id="s-work-end"
                  required
                  value={settings.work_end}
                  onValueChange={(v) => set("work_end", v)}
                />
              </Field>
            </div>
          </Card>

          {/* Jendela absensi */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Jendela Absensi</h2>
            <p className="mb-5 text-xs text-muted-foreground ">
              Berlaku untuk karyawan tanpa shift; karyawan ber-shift mengikuti jam shift.
            </p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field>
                <FieldLabel htmlFor="s-window-mode">
                  Mode Jendela
                </FieldLabel>
                <Select
                  id="s-window-mode"
                  value={settings.attendance_window_mode}
                  onValueChange={(v) => set("attendance_window_mode", v as AppSettings["attendance_window_mode"])}
                  options={[
                    { value: "off", label: "Off" },
                    { value: "mark", label: "Mark (tandai)" },
                    { value: "block", label: "Block (tolak di luar jendela)" },
                  ]}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="s-late-grace">
                  Toleransi Telat (menit)
                </FieldLabel>
                <ShadcnInput
                  id="s-late-grace"
                  type="number"
                  required
                  min={0}
                  max={1439}
                  value={Number.isNaN(settings.late_grace_minutes) ? "" : settings.late_grace_minutes}
                  onChange={(e) => set("late_grace_minutes", e.target.valueAsNumber)}
                />
              </Field>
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
              <FieldLabel htmlFor="s-absen-mode-both">
                <Field orientation="horizontal">
                  <RadioGroupItem value="both" id="s-absen-mode-both" />
                  <FieldContent>
                    <FieldTitle>Datang + Pulang</FieldTitle>
                    <FieldDescription>Karyawan absen saat masuk dan saat pulang kerja.</FieldDescription>
                  </FieldContent>
                </Field>
              </FieldLabel>
              <FieldLabel htmlFor="s-absen-mode-checkin_only">
                <Field orientation="horizontal">
                  <RadioGroupItem value="checkin_only" id="s-absen-mode-checkin_only" />
                  <FieldContent>
                    <FieldTitle>Datang Saja</FieldTitle>
                    <FieldDescription>Cukup satu absensi saat datang, tanpa absen pulang.</FieldDescription>
                  </FieldContent>
                </Field>
              </FieldLabel>
            </RadioGroup>
          </Card>

          {/* Hari kerja */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Hari Kerja</h2>
            <p className="mb-4 text-xs text-muted-foreground ">
              Hari dalam seminggu yang dihitung sebagai hari kerja.
            </p>
            <ToggleGroup
              multiple
              variant="outline"
              spacing={2}
              aria-label="Hari kerja"
              value={settings.workdays}
              onValueChange={(days) => set("workdays", days)}
              className="flex-wrap"
            >
              {DAYS.map((d) => (
                <ToggleGroupItem key={d.value} value={d.value}>
                  {d.label}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </Card>

          {/* Kebijakan foto */}
          <Card className="p-6">
            <h2 className="font-semibold text-foreground ">Kebijakan Foto</h2>
            <p className="mb-4 text-xs text-muted-foreground ">
              Kapan foto wajib diambil saat absensi.
            </p>
            <div className="max-w-xs">
              <Select
                aria-label="Kebijakan foto"
                value={settings.photo_policy}
                onValueChange={(v) => set("photo_policy", v as AppSettings["photo_policy"])}
                options={[
                  { value: "radius", label: "Sesuai radius lokasi" },
                  { value: "always", label: "Selalu wajib foto" },
                  { value: "off", label: "Tanpa foto" },
                ]}
              />
            </div>
          </Card>

          <div className="flex justify-end gap-2">
            <Button size="lg"
              type="submit"
              disabled={saving}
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
