"use client";

import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, clearToken, getToken } from "@/lib/api";
import AdminShell from "@/components/admin-shell";
import { Icon } from "@/components/icons";
import { Card, CardHeader, ErrorBanner, Pill, Spinner } from "@/components/ui";
import { Pagination, usePaged } from "@/components/pagination";

type DeviceStat = { device: string; count: number };

export default function DevicePage() {
  const router = useRouter();
  const [devices, setDevices] = useState<DeviceStat[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const paged = usePaged(devices);

  const load = useCallback(async () => {
    if (!getToken()) {
      router.replace("/login");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const d = await api<{ devices: DeviceStat[] }>("/admin/devices");
      setDevices(d.devices);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memuat device");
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

  const maxCount = devices.reduce((m, d) => Math.max(m, d.count), 0);
  const totalCount = devices.reduce((m, d) => m + d.count, 0);

  return (
    <AdminShell title="Device" subtitle="Perangkat yang digunakan untuk absensi">
      <ErrorBanner message={error} />

      {/* Summary cards */}
      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="flex items-center justify-between">
            <div className="min-w-0">
              <div className="text-3xl font-bold leading-none text-foreground ">{devices.length}</div>
              <div className="mt-2 text-sm font-medium text-muted-foreground ">Jenis Perangkat</div>
            </div>
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-accent text-primary  ">
              <Icon name="device" className="h-6 w-6" />
            </div>
          </div>
        </div>
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="flex items-center justify-between">
            <div className="min-w-0">
              <div className="text-3xl font-bold leading-none text-foreground ">{totalCount}</div>
              <div className="mt-2 text-sm font-medium text-muted-foreground ">Total Absensi</div>
            </div>
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-success/10 text-success  ">
              <Icon name="calendar-check" className="h-6 w-6" />
            </div>
          </div>
        </div>
        <div className="rounded-2xl bg-card p-5 shadow-sm ring-1 ring-border  ">
          <div className="flex items-center justify-between">
            <div className="min-w-0">
              <div className="text-3xl font-bold leading-none text-foreground ">
                {devices[0]?.device || "—"}
              </div>
              <div className="mt-2 text-sm font-medium text-muted-foreground ">Perangkat Terpopuler</div>
            </div>
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-warning/10 text-warning  ">
              <Icon name="chart-bar" className="h-6 w-6" />
            </div>
          </div>
        </div>
      </div>

      <Card>
        <CardHeader
          title="Daftar Perangkat"
          subtitle="Diurutkan berdasarkan jumlah penggunaan"
          right={
            <span className="rounded-full bg-accent px-3 py-1 text-xs font-semibold text-primary  ">
              {devices.length} perangkat
            </span>
          }
        />
        <div className="overflow-x-auto">
          {loading ? (
            <Spinner />
          ) : (
            <ShadcnTable className="w-full text-sm">
              <ShadcnTableHeader>
                <ShadcnTableRow className="border-b border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground  ">
                  <ShadcnTableHead className="px-6 py-3">#</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3">Perangkat</ShadcnTableHead>
                  <ShadcnTableHead className="px-6 py-3 text-right">Jumlah Absensi</ShadcnTableHead>
                  <ShadcnTableHead className="w-1/3 px-6 py-3">Proporsi</ShadcnTableHead>
                </ShadcnTableRow>
              </ShadcnTableHeader>
              <ShadcnTableBody>
                {paged.rows.map((d, i) => {
                  const pct = totalCount > 0 ? Math.round((d.count / totalCount) * 100) : 0;
                  return (
                    <ShadcnTableRow key={d.device} className="border-b border-border transition-colors hover:bg-muted/60  ">
                      <ShadcnTableCell className="px-6 py-3 text-muted-foreground ">{paged.start + i + 1}</ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center gap-3">
                          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-muted text-muted-foreground  ">
                            <Icon name="device" className="h-4 w-4" />
                          </div>
                          <span className="font-medium text-foreground ">{d.device}</span>
                        </div>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3 text-right">
                        <Pill className="bg-accent text-primary  ">{d.count}</Pill>
                      </ShadcnTableCell>
                      <ShadcnTableCell className="px-6 py-3">
                        <div className="flex items-center gap-2">
                          <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted ">
                            <div
                              className="h-full rounded-full bg-primary"
                              style={{ width: `${maxCount > 0 ? (d.count / maxCount) * 100 : 0}%` }}
                            />
                          </div>
                          <span className="w-10 text-right text-xs font-semibold text-muted-foreground ">{pct}%</span>
                        </div>
                      </ShadcnTableCell>
                    </ShadcnTableRow>
                  );
                })}
                {devices.length === 0 && !loading && (
                  <ShadcnTableRow>
                    <ShadcnTableCell colSpan={4} className="px-6 py-10 text-center text-muted-foreground ">
                      Belum ada data perangkat
                    </ShadcnTableCell>
                  </ShadcnTableRow>
                )}
              </ShadcnTableBody>
            </ShadcnTable>
          )}
        </div>
        {!loading && <Pagination {...paged.pager} />}
      </Card>
    </AdminShell>
  );
}
