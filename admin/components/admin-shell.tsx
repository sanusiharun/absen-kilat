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
import { Separator } from "@/components/ui/separator";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ChevronRightIcon, ChevronsUpDownIcon, LogOutIcon, UserIcon } from "lucide-react";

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

  // Dua menu bisa menunjuk href yang sama (mis. "Pengguna" dan "Akses Menu"):
  // hanya yang pertama ditandai aktif.
  const allNav = [...navItems, ...navBottom];
  const isCurrent = (item: NavItem) =>
    isActive(item.href) && allNav.find((n) => n.href === item.href)?.key === item.key;

  const navLink = (item: NavItem) => (
    <SidebarMenuItem key={`${item.key}:${item.href}`}>
      <SidebarMenuButton isActive={isCurrent(item)} tooltip={item.label} render={<Link href={item.href} />}>
        <Icon name={item.icon} className="size-[18px]" />
        <span>{item.label}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );

  const navGroup = (label: string, children: NavItem[]) => {
    const active = children.some(isCurrent);
    return (
      <Collapsible key={label} defaultOpen={active} className="group/collapsible" render={<SidebarMenuItem />}>
        <CollapsibleTrigger render={<SidebarMenuButton isActive={active} tooltip={label} />}>
          <Icon name={label === "Absensi" ? "calendar-check" : label === "Laporan" ? "chart-bar" : "clock"} className="size-[18px]" />
          <span>{label}</span>
          <ChevronRightIcon className="ml-auto transition-transform duration-200 group-data-open/collapsible:rotate-90" />
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub>
            {children.map((c) => (
              <SidebarMenuSubItem key={c.href}>
                <SidebarMenuSubButton isActive={isCurrent(c)} render={<Link href={c.href} />}>
                  <span>{c.label}</span>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
      </Collapsible>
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

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" tooltip={branding.name} render={<Link href="/dashboard" />}>
                <div
                  className="flex aspect-square size-8 items-center justify-center overflow-hidden rounded-lg text-sm font-bold text-white"
                  style={{ backgroundColor: branding.theme_color }}
                >
                  {branding.logo_url ? (
                    <Image src={mediaURL(branding.logo_url)} alt="" width={32} height={32} unoptimized className="size-full object-contain" />
                  ) : (
                    branding.name.slice(0, 1).toUpperCase()
                  )}
                </div>
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <span className="truncate font-semibold">{branding.name}</span>
                  <span className="truncate text-xs text-muted-foreground">Admin Dashboard</span>
                </div>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>

        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupLabel>Menu Utama</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {groupReports(groupSchedule(groupAttendance(navItems))).map((entry) =>
                  "group" in entry ? navGroup(entry.group, entry.children) : navLink(entry.item),
                )}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
          {navBottom.length > 0 && (
            <SidebarGroup>
              <SidebarGroupLabel>Pengaturan</SidebarGroupLabel>
              <SidebarGroupContent>
                <SidebarMenu>{navBottom.map(navLink)}</SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          )}
        </SidebarContent>

        <SidebarFooter>
          <NavUser me={me} onLogout={logout} />
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>

      <SidebarInset className="min-w-0 bg-background">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-card px-4 py-4 md:px-8">
          <div className="flex min-w-0 items-center gap-3">
            <SidebarTrigger className="-ml-1" aria-label="Buka/tutup menu" />
            <Separator orientation="vertical" className="mr-2 data-vertical:h-4 data-vertical:self-auto" />
            <div className="min-w-0">
              <h1 className="text-xl font-bold text-foreground">{title}</h1>
              {subtitle && <p className="text-sm text-muted-foreground">{subtitle}</p>}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 md:gap-3">
            {typeof actions === "function" ? actions(visibleMenus) : actions}
            {themeToggleBtn}
          </div>
        </header>

        <main className="p-4 md:p-8">
          {sessionEnded ? (
            <Card className="mx-auto flex max-w-md flex-col items-center rounded-2xl px-6 py-14 text-center shadow-sm ring-1 ring-border">
              <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-warning/10 text-warning  ">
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
              <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-destructive/10 text-destructive  ">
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
                <p className="mb-6 text-sm text-muted-foreground ">
                  Alur jadwal kerja: 1. buat shift di {scheduleStep("shift", "Master Shift")}, lalu 2. tugaskan ke
                  pegawai di {scheduleStep("roster", "Roster Pegawai")}.
                </p>
              )}
              {children}
            </>
          )}
        </main>
      </SidebarInset>
    </SidebarProvider>
  );
}

// Menu akun di footer sidebar: komposisi resmi "NavUser" (sidebar-07).
function NavUser({ me, onLogout }: { me: Me | null; onLogout: () => void }) {
  const { isMobile } = useSidebar();
  const name = me?.name || "Admin";
  const identity = (
    <>
      <Avatar name={name} src={me?.avatar_url} size="size-8 text-xs" />
      <div className="grid flex-1 text-left text-sm leading-tight">
        <span className="truncate font-medium">{name}</span>
        <span className="truncate text-xs text-muted-foreground">{me?.email || ""}</span>
      </div>
    </>
  );
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<SidebarMenuButton size="lg" className="aria-expanded:bg-muted" aria-label="Menu akun" />}
          >
            {identity}
            <ChevronsUpDownIcon className="ml-auto size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent className="min-w-56" side={isMobile ? "bottom" : "right"} align="end" sideOffset={4}>
            <DropdownMenuGroup>
              <DropdownMenuLabel className="p-0 font-normal">
                <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">{identity}</div>
              </DropdownMenuLabel>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem render={<Link href="/akun-admin" />}>
                <UserIcon />
                Akun Admin
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={onLogout}>
              <LogOutIcon />
              Keluar
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
