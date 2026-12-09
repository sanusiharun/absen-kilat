"use client";

/* Shared admin layout: sidebar (with active state), mobile top bar + drawer, header.
 * Every admin page renders inside <AdminShell title=... subtitle=...>. */

import Link from "next/link";
import Image from "next/image";
import { usePathname } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { UnauthorizedError, api, brandingApi, getToken, mediaURL, redirectToLogin } from "@/lib/api";
import { DEFAULT_BRANDING, type BrandingConfig } from "@absenkilat/capabilities";
import { useTheme } from "@/lib/theme";
import { groupAttendance, groupReports, groupSchedule } from "@/lib/nav-group";
import { Icon, type IconName } from "@/components/icons";
import { Avatar, Button, Card } from "@/components/ui";
import { Sheet, SheetClose, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";

export type Me = {
  id: string;
  email: string;
  name: string;
  avatar_url?: string;
  role: string;
  is_active: boolean;
  is_email_verified: boolean;
  notification_enabled: boolean;
};

type NavItem = { key: string; label: string; href: string; icon: IconName };

// Menu yang boleh dibuka datang dari server (GET /me/permissions), bukan dari
// daftar hardcoded di frontend. Dengan begitu akses bisa diatur per user tanpa
// menyentuh kode admin; backend tetap menolak route yang tidak diizinkan.
type MenuAccess = { key: string; label: string; href: string; actions: string[] };

const MENU_ICONS: Record<string, IconName> = {
  dashboard: "dashboard",
  pengguna: "users",
  absensi: "calendar-check",
  laporan: "chart-bar",
  lokasi: "map-pin",
  shift: "clock",
  roster: "calendar",
  device: "device",
  cuti: "calendar",
  lembur: "calendar-check",
  proyek: "map-pin",
  approval: "check-list",
  pengaturan: "settings",
  "akun-admin": "user",
};

// Menu yang ditampilkan pada grup bawah (bukan grup "Menu Utama").
const BOTTOM_MENU_KEYS = ["pengaturan"];

const ROLE_KEY = "absenkilat_role";
const ADMIN_ROLES = ["super_admin", "hr", "supervisor"];

function toNavItem(menu: MenuAccess): NavItem {
  return { key: menu.key, label: menu.label, href: menu.href, icon: MENU_ICONS[menu.key] ?? "dashboard" };
}

export default function AdminShell({
  title,
  subtitle,
  actions,
  children,
}: {
  title: string;
  subtitle?: string;
  actions?: React.ReactNode | ((menus: readonly MenuAccess[]) => React.ReactNode);
  children: React.ReactNode;
}) {
  const pathname = usePathname();
  const { theme, toggle } = useTheme();
  const [me, setMe] = useState<Me | null>(null);
  const [role, setRole] = useState<string | null>(null);
  const [menus, setMenus] = useState<MenuAccess[]>([]);
  const [menusLoaded, setMenusLoaded] = useState(false);
  // true saat sesi tidak bisa dipulihkan: tampilkan panel "sesi berakhir",
  // bukan dashboard setengah kosong dengan banner error.
  const [sessionEnded, setSessionEnded] = useState(false);
  const [branding, setBranding] = useState<BrandingConfig>(DEFAULT_BRANDING);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const loadMe = useCallback(async () => {
    if (!getToken()) {
      redirectToLogin("required");
      return;
    }
    try {
      const data = await api<Me>("/me");
      setMe(data);
      setRole(data.role);
      try {
        window.localStorage.setItem(ROLE_KEY, data.role);
      } catch {}
      // Menu diambil terpisah supaya kegagalan endpoint permission tidak
      // mengeluarkan user dari sesi yang valid.
      try {
        const perms = await api<{ menus: MenuAccess[] }>("/me/permissions");
        setMenus(perms.menus ?? []);
      } catch {
        setMenus([]);
      } finally {
        setMenusLoaded(true);
      }
    } catch (err) {
      if (err instanceof UnauthorizedError) {
        // lib/api sudah membersihkan token & mengarahkan ke /login.
        setSessionEnded(true);
        return;
      }
      if (err instanceof Error && /401/.test(err.message)) {
        redirectToLogin("expired");
        setSessionEnded(true);
        return;
      }
      // Gagal memuat /me tanpa 401: biarkan dashboard memakai data kosong.
      setMe(null);
    } finally {
      setMenusLoaded(true);
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state loading.
    loadMe();
  }, [loadMe]);

  useEffect(() => {
    let active = true;
    brandingApi.get().then((value) => {
      if (active) setBranding(value);
    });
    return () => {
      active = false;
    };
  }, []);

  // Mobile menu is an accessible shadcn Sheet; closing on desktop keeps the
  // hidden drawer from trapping focus after a breakpoint change.
  useEffect(() => {
    const desktop = window.matchMedia("(min-width: 64rem)");
    const close = () => {
      if (desktop.matches) setDrawerOpen(false);
    };
    desktop.addEventListener("change", close);
    return () => desktop.removeEventListener("change", close);
  }, []);

  const logout = () => {
    try {
      window.localStorage.removeItem(ROLE_KEY);
    } catch {}
    redirectToLogin("required");
  };

  // Akses ditolak jika role sudah termuat dan bukan admin (employee / tak dikenal).
  const denied = role !== null && !ADMIN_ROLES.includes(role);
  // Nav dirender dari permission server. Saat masih memuat, jangan tampilkan
  // menu default apa pun supaya tidak ada menu "berkedip" yang ternyata ditolak.
  const visibleMenus = denied || !menusLoaded ? [] : menus;
  const navItems = visibleMenus.filter((m) => !BOTTOM_MENU_KEYS.includes(m.key)).map(toNavItem);
  // "Tim Saya" bukan menu server tersendiri: datanya (GET /admin/team/attendance)
  // dijaga izin approval.view, jadi tampil mengikuti izin itu.
  if (visibleMenus.some((m) => m.key === "approval" && m.actions.includes("view"))) {
    navItems.splice(1, 0, { key: "tim", label: "Tim Saya", href: "/tim", icon: "users" });
  }
  const navBottom = visibleMenus.filter((m) => BOTTOM_MENU_KEYS.includes(m.key)).map(toNavItem);

  const isActive = (href: string) =>
    href === "/dashboard" || href === "/laporan" ? pathname === href : pathname.startsWith(href);

  const navLink = (item: NavItem) => {
    const active = isActive(item.href);
    return (
      <Link
        key={item.href}
        href={item.href}
        className={`mb-1 flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left transition-colors ${
          active
            ? "bg-sidebar-accent font-semibold text-sidebar-accent-foreground"
            : "font-medium text-muted-foreground hover:bg-muted hover:text-foreground"
        }`}
      >
        <Icon name={item.icon} className="h-[18px] w-[18px]" />
        {item.label}
      </Link>
    );
  };

  const navGroup = (label: string, children: NavItem[]) => {
    const active = children.some((c) => isActive(c.href));
    return (
      <details key={label} open={active} className="group mb-1">
        <summary
          className={`flex cursor-pointer list-none items-center gap-3 rounded-lg px-3 py-2 transition-colors hover:bg-muted [&::-webkit-details-marker]:hidden ${
            active
              ? "font-semibold text-sidebar-accent-foreground"
              : "font-medium text-muted-foreground hover:text-foreground"
          }`}
        >
          <Icon name={label === "Absensi" ? "calendar-check" : label === "Laporan" ? "chart-bar" : "clock"} className="h-[18px] w-[18px]" />
          <span className="flex-1">{label}</span>
          <Icon name="chevron-down" className="h-4 w-4 transition-transform group-open:rotate-180" />
        </summary>
        <div className="mt-1 pl-4">{children.map(navLink)}</div>
      </details>
    );
  };

  // Petunjuk alur di halaman Jadwal Kerja. Tautan hanya untuk menu yang diizinkan.
  const scheduleStep = (key: string, label: string) =>
    visibleMenus.some((m) => m.key === key) && pathname !== `/${key}` ? (
      <Link href={`/${key}`} className="font-semibold text-primary underline">
        {label}
      </Link>
    ) : (
      <strong>{label}</strong>
    );

  const themeToggleBtn = (
    <Button
      type="button"
      title={theme === "light" ? "Ganti ke mode gelap" : "Ganti ke mode terang"}
      aria-label={theme === "light" ? "Ganti ke mode gelap" : "Ganti ke mode terang"}
      onClick={toggle}
      variant="outline"
      size="icon"
      className="rounded-full text-muted-foreground"
    >
      <Icon name={theme === "light" ? "moon" : "sun"} className="h-[18px] w-[18px]" />
    </Button>
  );

  // Isi menu dipakai bersama oleh sidebar desktop dan drawer layar kecil.
  const sidebarContent = (closeButton?: React.ReactNode) => (
    <>
      {/* Brand */}
      <div className="flex items-center gap-3 border-b border-border px-5 py-5">
        <div className="flex h-10 w-10 items-center justify-center overflow-hidden rounded-xl text-base font-bold text-white shadow-sm" style={{ backgroundColor: branding.theme_color }}>
          {branding.logo_url ? <Image src={mediaURL(branding.logo_url)} alt="" width={40} height={40} unoptimized className="h-full w-full object-contain" /> : branding.name.slice(0, 1).toUpperCase()}
        </div>
        <div>
          <div className="text-sm font-bold leading-tight text-foreground">{branding.name}</div>
          <div className="text-xs text-muted-foreground">Admin Dashboard</div>
        </div>
        {closeButton}
      </div>

      {/* Nav */}
      <nav className="flex-1 overflow-y-auto px-3 py-4 text-sm">
        <div className="mb-1.5 px-3 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
          Menu Utama
        </div>
        {groupReports(groupSchedule(groupAttendance(navItems))).map((entry) =>
          "group" in entry ? navGroup(entry.group, entry.children) : navLink(entry.item),
        )}

        {navBottom.length > 0 && (
          <>
            <div className="mb-1.5 mt-5 px-3 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
              Pengaturan
            </div>
            {navBottom.map(navLink)}
          </>
        )}
      </nav>

      {/* Account info section (clickable -> profil login) + logout */}
      <div className="border-t border-border p-4">
        <div className="flex items-center gap-3 rounded-xl bg-muted p-3 transition-colors hover:bg-secondary">
          <Link href="/akun-admin" className="flex min-w-0 flex-1 items-center gap-3">
            <Avatar name={me?.name || "Admin"} src={me?.avatar_url} size="h-10 w-10 text-sm" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-semibold text-foreground">
                {me?.name || "Admin"}
              </div>
              <div className="truncate text-xs text-muted-foreground">{me?.email || ""}</div>
            </div>
          </Link>
          <Button
            type="button"
            onClick={logout}
            title="Keluar"
            aria-label="Keluar"
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground"
          >
            <Icon name="logout" className="h-4 w-4" />
          </Button>
        </div>
      </div>
    </>
  );

  return (
    <Sheet open={drawerOpen} onOpenChange={setDrawerOpen}>
    <div className="min-h-screen bg-background">
      {/* ===== Sidebar (desktop) ===== */}
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground lg:flex">
        {sidebarContent()}
      </aside>

      {/* ===== Drawer menu (di bawah lg) ===== */}
      <SheetContent
        side="left"
        showCloseButton={false}
        className="h-dvh max-h-none w-72 max-w-[85vw] border-sidebar-border bg-sidebar p-0 text-sidebar-foreground lg:hidden"
      >
        <SheetTitle className="sr-only">Menu</SheetTitle>
        <div
          className="flex h-full flex-col"
          onClick={(e) => {
            const target = e.target as Element;
            if (target.closest("a")) setDrawerOpen(false);
          }}
        >
          {sidebarContent(
            <SheetClose
              render={
                <Button type="button" variant="ghost" size="icon" aria-label="Tutup menu" className="ml-auto" />
              }
            >
              <Icon name="x" className="h-5 w-5" />
            </SheetClose>,
          )}
        </div>
      </SheetContent>

      {/* ===== Main ===== */}
      <div className="lg:pl-64">
        {/* Mobile top bar */}
        <div className="flex items-center justify-between border-b border-border bg-card px-4 py-3 lg:hidden">
          <div className="flex items-center gap-2">
            <SheetTrigger render={<Button type="button" variant="ghost" size="icon" aria-label="Buka menu" />}>
              <Icon name="menu" className="h-5 w-5" />
            </SheetTrigger>
            <div className="flex h-8 w-8 items-center justify-center overflow-hidden rounded-lg text-sm font-bold text-white" style={{ backgroundColor: branding.theme_color }}>
              {branding.logo_url ? <Image src={mediaURL(branding.logo_url)} alt="" width={32} height={32} unoptimized className="h-full w-full object-contain" /> : branding.name.slice(0, 1).toUpperCase()}
            </div>
            <span className="text-sm font-bold text-foreground">{branding.name}</span>
          </div>
          <div className="flex items-center gap-2">
            {themeToggleBtn}
            <Button type="button" onClick={logout} variant="outline" size="sm">
              Logout
            </Button>
          </div>
        </div>

        {/* Header */}
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-card px-4 py-4 md:px-8">
          <div>
            <h1 className="text-xl font-bold text-foreground">{title}</h1>
            {subtitle && <p className="text-sm text-muted-foreground">{subtitle}</p>}
          </div>
          <div className="flex flex-wrap items-center gap-2 md:gap-3">
            {typeof actions === "function" ? actions(visibleMenus) : actions}
            {themeToggleBtn}
          </div>
        </header>

        <main className="p-4 md:p-8">
          {sessionEnded ? (
            <Card className="mx-auto flex max-w-md flex-col items-center rounded-2xl px-6 py-14 text-center shadow-sm ring-1 ring-border">
              <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-amber-100 text-amber-600 dark:bg-amber-500/15 dark:text-amber-400">
                <Icon name="clock" className="h-8 w-8" />
              </div>
              <h2 className="mt-5 text-xl font-bold text-foreground">Sesi berakhir</h2>
              <p className="mt-2 text-sm text-muted-foreground">
                Sesi Anda sudah berakhir karena tidak ada aktivitas dalam waktu lama. Silakan masuk kembali —
                data yang tadi sedang dibuka akan dimuat ulang setelah Anda masuk.
              </p>
              <Button
                type="button"
                onClick={() => redirectToLogin("expired")}
                className="mt-6"
              >
                <Icon name="logout" className="h-4 w-4" />
                Masuk kembali
              </Button>
            </Card>
          ) : denied ? (
            <Card className="mx-auto flex max-w-md flex-col items-center rounded-2xl px-6 py-14 text-center shadow-sm ring-1 ring-border">
              <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-red-100 text-red-600 dark:bg-red-500/15 dark:text-red-400">
                <Icon name="lock" className="h-8 w-8" />
              </div>
              <h2 className="mt-5 text-xl font-bold text-foreground">Akses Ditolak</h2>
              <p className="mt-2 text-sm text-muted-foreground">
                Akun Anda tidak memiliki izin untuk mengakses dashboard admin. Silakan hubungi administrator jika
                menurut Anda ini sebuah kesalahan.
              </p>
              <Button type="button" onClick={logout} className="mt-6">
                <Icon name="logout" className="h-4 w-4" />
                Keluar
              </Button>
            </Card>
          ) : (
            <>
              {(pathname === "/shift" || pathname === "/roster") && (
                <p className="mb-6 text-sm text-slate-600 dark:text-slate-300">
                  Alur jadwal kerja: 1. buat shift di {scheduleStep("shift", "Master Shift")}, lalu 2. tugaskan ke
                  pegawai di {scheduleStep("roster", "Roster Pegawai")}.
                </p>
              )}
              {children}
            </>
          )}
        </main>
      </div>
    </div>
    </Sheet>
  );
}
