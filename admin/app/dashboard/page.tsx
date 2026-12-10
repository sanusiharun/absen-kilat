"use client";

import {
  Card as ShadcnCard,
  CardContent,
  CardDescription,
  CardHeader as ShadcnCardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Table as ShadcnTable, TableBody as ShadcnTableBody, TableCell as ShadcnTableCell, TableHead as ShadcnTableHead, TableHeader as ShadcnTableHeader, TableRow as ShadcnTableRow } from "@/components/ui/table";

import { Pagination, usePaged } from "@/components/pagination";
import Link from "next/link";
import { useState } from "react";
import { AttendanceStatusDonut, AttendanceTrendChart, LocationBarChart } from "@/components/attendance-charts";
import { api } from "@/lib/api";
import { Section, SectionError, useSection, useVisible } from "@/components/section";
import AdminShell from "@/components/admin-shell";
import { Icon, type IconName } from "@/components/icons";
import { Avatar, Empty, StatCard as KruStatCard, Card, CardHeader } from "@/components/ui";
import { Select } from "@/components/fields";

type Stats = {
  total_users: number;
  present: number;
  late: number;
  absent: number;
  present_pct: number;
  late_pct: number;
  absent_pct: number;
};
type Trend = { date: string; present: number; late: number; absent: number };
type Loc = { location: string; count: number };
type AdminUser = {
  id: string;
  email: string;
  name: string;
  role: string;
  is_active: boolean;
  is_email_verified: boolean;
  avatar_url?: string;
  created_at?: string;
};
type LeavePending = {
  id: string;
  user_name?: string;
  user_email?: string;
  leave_type: string;
  start_date: string;
  end_date: string;
  status: string;
};

type Tone = "indigo" | "green" | "orange" | "pink" | "blue";
const TONE_ICON: Record<Tone, string> = {
  indigo: "bg-accent text-primary",
  green: "bg-success/10 text-success",
  orange: "bg-warning/10 text-warning",
  pink: "bg-destructive/10 text-destructive",
  blue: "bg-info/10 text-info",
};

export default function DashboardPage() {
  const [days, setDays] = useState(7);
  const [chartsRef, chartsVisible] = useVisible();
  const [usersRef, usersVisible] = useVisible();
  const statsSection = useSection((signal) => api<Stats>("/admin/stats", { signal }));
  const leaveSection = useSection((signal) => api<{ leaves: LeavePending[] }>("/admin/leave/pending", { signal }));
  const trendSection = useSection(
    (signal) => api<{ trends: Trend[] }>(`/admin/trends?days=${days}`, { signal }),
    String(days),
    chartsVisible,
  );
  const locSection = useSection(
    (signal) => api<{ locations: Loc[] }>("/admin/locations", { signal }),
    "",
    chartsVisible,
  );
  const userSection = useSection(
    (signal) => api<{ users: AdminUser[] }>("/admin/users", { signal }),
    "",
    usersVisible,
  );
  const stats = statsSection.data;
  const leaves = leaveSection.data?.leaves ?? [];
  const users = userSection.data?.users ?? [];
  const pagedUsers = usePaged(users);

  return (
    <AdminShell
      title="Dashboard"
      subtitle="Ringkasan aktivitas dan data absensi"
      actions={
        <>
          {/* Date filter */}
          <Select
            value={String(days)}
            onValueChange={(v) => setDays(Number(v))}
            size="sm"
            aria-label="Rentang hari"
            className="w-40 rounded-full"
            options={[
              { value: "7", label: "7 Hari Terakhir" },
              { value: "14", label: "14 Hari Terakhir" },
              { value: "30", label: "30 Hari Terakhir" },
            ]}
          />

          {/* Notifications */}
          <Button size="icon-lg" variant="outline"
            type="button"
            title="Notifikasi"
            className="relative"
          >
            <Icon name="bell" className="h-[18px] w-[18px]" />
            <span className="absolute right-2 top-2 h-2 w-2 rounded-full bg-pink-500" />
          </Button>
        </>
      }
    >
      <SectionError message={statsSection.error} onRetry={statsSection.reload} />

      {/* Stat cards */}
      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Pengguna"
          value={stats?.total_users}
          sub="total akun terdaftar"
          icon="users"
          tone="indigo"
        />
        <StatCard
          label="Presensi Hari Ini"
          value={stats?.present}
          sub={`${stats?.present_pct?.toFixed(1) ?? "0.0"}% dari total`}
          icon="calendar"
          tone="green"
        />
        <StatCard
          label="Terlambat Hari Ini"
          value={stats?.late}
          sub={`${stats?.late_pct?.toFixed(1) ?? "0.0"}% dari total`}
          icon="clock"
          tone="orange"
        />
        <StatCard
          label="Tidak Hadir"
          value={stats?.absent}
          sub={`${stats?.absent_pct?.toFixed(1) ?? "0.0"}% dari total`}
          icon="user-x"
          tone="pink"
        />
      </div>

      {/* Cuti widget */}
      <Link href="/cuti" className="group/leave mb-6 block rounded-xl outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
      <ShadcnCard className="transition-colors group-hover/leave:bg-muted/50">
      <CardContent className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-4">
          <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-accent text-primary  ">
            <Icon name="calendar" className="h-6 w-6" />
          </div>
          <div>
            <div className="text-sm font-medium text-muted-foreground ">Pengajuan Cuti</div>
            <div className="mt-1 flex items-baseline gap-2">
              <span className="text-3xl font-bold leading-none text-foreground ">
                {leaveSection.data ? leaves.length : "—"}
              </span>
              <span className="text-sm text-muted-foreground ">
                {leaveSection.error ? "gagal dimuat" : "menunggu persetujuan"}
              </span>
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {leaves.slice(0, 3).map((lv) => (
            <Badge key={lv.id} variant="secondary">
              {lv.user_name || lv.user_email || "Tanpa nama"}
            </Badge>
          ))}
          {leaves.length > 3 && (
            <span className="text-xs text-muted-foreground ">+{leaves.length - 3} lainnya</span>
          )}
          <span className={buttonVariants({ variant: "outline", size: "sm" })}>
            Kelola Cuti
            <Icon name="chevron-down" data-icon="inline-end" className="-rotate-90" />
          </span>
        </div>
      </CardContent>
      </ShadcnCard>
      </Link>

      {/* Charts row */}
      <div ref={chartsRef} className="mb-6 grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* Line chart */}
        <ShadcnCard>
          <ShadcnCardHeader>
            <CardTitle role="heading" aria-level={2}>Grafik Presensi</CardTitle>
            <CardDescription>{days} hari terakhir</CardDescription>
          </ShadcnCardHeader>
          <CardContent>
          <Section state={trendSection} minHeight={220}>
          {({ trends }) => trends.length === 0 ? (
            <Empty height={220} />
          ) : (
            <AttendanceTrendChart data={trends} className="h-[220px]" />
          )}
          </Section>
          </CardContent>
        </ShadcnCard>

        {/* Donut */}
        <ShadcnCard>
          <ShadcnCardHeader>
            <CardTitle role="heading" aria-level={2}>Presensi per Status</CardTitle>
          </ShadcnCardHeader>
          <CardContent>
          <Section state={statsSection} minHeight={220}>
          {(st) => st.present + st.late + st.absent === 0 ? (
            <Empty height={220} />
          ) : (
            <AttendanceStatusDonut present={st.present} late={st.late} absent={st.absent} />
          )}
          </Section>
          </CardContent>
        </ShadcnCard>

        {/* Bar chart */}
        <ShadcnCard>
          <ShadcnCardHeader>
            <CardTitle role="heading" aria-level={2}>Absensi per Lokasi (Top 5)</CardTitle>
          </ShadcnCardHeader>
          <CardContent>
          <Section state={locSection} minHeight={220}>
          {({ locations }) => locations.length === 0 ? (
            <Empty height={220} />
          ) : (
            <LocationBarChart data={[...locations].sort((a, b) => b.count - a.count).slice(0, 5)} />
          )}
          </Section>
          </CardContent>
        </ShadcnCard>
      </div>

      {/* Users table */}
      <div ref={usersRef}>
      <Card>
        <CardHeader
          title="Manajemen Pengguna"
          subtitle="Daftar akun terdaftar di sistem"
          right={<Badge variant="secondary">{userSection.data ? users.length : "—"} pengguna</Badge>}
        />
        <Section state={userSection} minHeight={400}>
        {() => (
        <div className="overflow-x-auto">
          <ShadcnTable className="w-full text-sm">
            <ShadcnTableHeader>
              <ShadcnTableRow className="border-b border-border text-left text-xs font-semibold uppercase tracking-wide text-muted-foreground  ">
                <ShadcnTableHead className="px-6 py-3">Nama</ShadcnTableHead>
                <ShadcnTableHead className="px-6 py-3">Email</ShadcnTableHead>
                <ShadcnTableHead className="px-6 py-3">Role</ShadcnTableHead>
                <ShadcnTableHead className="px-6 py-3">Status</ShadcnTableHead>
              </ShadcnTableRow>
            </ShadcnTableHeader>
            <ShadcnTableBody>
              {pagedUsers.rows.map((u) => (
                <ShadcnTableRow key={u.id} className="border-b border-border transition-colors hover:bg-muted/60  ">
                  <ShadcnTableCell className="px-6 py-3">
                    <div className="flex items-center gap-3">
                      <Avatar name={u.name} src={u.avatar_url} size="h-8 w-8 text-xs" />
                      <span className="font-medium text-foreground ">{u.name || "—"}</span>
                    </div>
                  </ShadcnTableCell>
                  <ShadcnTableCell className="px-6 py-3 text-muted-foreground ">{u.email}</ShadcnTableCell>
                  <ShadcnTableCell className="px-6 py-3">
                    <span
                      className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-medium ${
                        u.role === "admin"
                          ? "bg-accent text-primary  "
                          : "bg-muted text-muted-foreground  "
                      }`}
                    >
                      {u.role === "admin" ? "Admin" : "Karyawan"}
                    </span>
                  </ShadcnTableCell>
                  <ShadcnTableCell className="px-6 py-3">
                    <span
                      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                        u.is_active ? "bg-success/10 text-success  " : "bg-destructive/10 text-destructive  "
                      }`}
                    >
                      <span className={`h-1.5 w-1.5 rounded-full ${u.is_active ? "bg-success" : "bg-destructive"}`} />
                      {u.is_active ? "Aktif" : "Nonaktif"}
                    </span>
                  </ShadcnTableCell>
                </ShadcnTableRow>
              ))}
              {users.length === 0 && (
                <ShadcnTableRow>
                  <ShadcnTableCell colSpan={4} className="px-6 py-10 text-center text-muted-foreground ">
                    Belum ada data pengguna
                  </ShadcnTableCell>
                </ShadcnTableRow>
              )}
            </ShadcnTableBody>
          </ShadcnTable>
        </div>
        )}
        </Section>
        <Pagination {...pagedUsers.pager} />
      </Card>
      </div>
    </AdminShell>
  );
}

/* ---------- Sub-components ---------- */

function StatCard({
  label,
  value,
  sub,
  icon,
  tone,
}: {
  label: string;
  value?: number;
  sub?: string;
  icon: IconName;
  tone: Tone;
}) {
  return <KruStatCard label={label} value={value ?? "—"} description={sub} icon={icon} iconClassName={TONE_ICON[tone]} />;
}
