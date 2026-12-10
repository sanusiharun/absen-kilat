"use client";

/* KruHub domain adapters over the installed shadcn/ui primitives. */

import type { ReactNode } from "react";
import { CircleAlertIcon, CircleCheckIcon } from "lucide-react";
import { mediaURL } from "@/lib/api";
import { Icon, avatarColor, initials } from "@/components/icons";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Alert, AlertAction, AlertDescription } from "@/components/ui/alert";
import {
  Avatar as ShadcnAvatar,
  AvatarFallback,
  AvatarImage,
} from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import {
  Card as ShadcnCard,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader as ShadcnCardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Empty as ShadcnEmpty,
  EmptyHeader,
  EmptyTitle,
  EmptyDescription,
  EmptyMedia,
} from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";

export { Button };

export function Avatar({ name, src, size }: { name: string; src?: string; size: string }) {
  const resolved = mediaURL(src);
  return (
    <ShadcnAvatar className={cn(size, "shrink-0 ring-2 ring-white ")}>
      {resolved && <AvatarImage src={resolved} alt={name} />}
      <AvatarFallback className={cn("font-semibold text-white", avatarColor(name || "?"))}>
        {initials(name || "?")}
      </AvatarFallback>
    </ShadcnAvatar>
  );
}

export function Empty({ height = 160 }: { height?: number }) {
  return (
    <ShadcnEmpty
      role="status"
      aria-live="polite"
      className="gap-1 border-0 p-0 text-xs text-muted-foreground"
      style={{ height: `${height}px` }}
    >
      <EmptyHeader className="gap-1">
        <EmptyTitle className="font-normal text-xs text-muted-foreground">
          Belum ada data
        </EmptyTitle>
      </EmptyHeader>
    </ShadcnEmpty>
  );
}

/** Keadaan kosong (pola resmi shadcn Empty: media ikon, judul, deskripsi). */
export function EmptyState({
  icon,
  title,
  description,
  className,
}: {
  icon?: Parameters<typeof Icon>[0]["name"];
  title: ReactNode;
  description?: ReactNode;
  className?: string;
}) {
  return (
    <ShadcnEmpty className={className}>
      <EmptyHeader>
        {icon && (
          <EmptyMedia variant="icon">
            <Icon name={icon} />
          </EmptyMedia>
        )}
        <EmptyTitle>{title}</EmptyTitle>
        {description && <EmptyDescription>{description}</EmptyDescription>}
      </EmptyHeader>
    </ShadcnEmpty>
  );
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <ShadcnCard
      className={cn(
        // Halaman menyusun header/padding sendiri; tampilan kartu tetap resmi.
        "gap-0 py-0",
        className,
      )}
    >
      {children}
    </ShadcnCard>
  );
}

export function CardHeader({
  title,
  subtitle,
  right,
}: {
  title: string;
  subtitle?: string;
  right?: ReactNode;
}) {
  return (
    <ShadcnCardHeader className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-6 py-4">
      <div className="min-w-0">
        <CardTitle role="heading" aria-level={2} className="font-semibold text-foreground">
          {title}
        </CardTitle>
        {subtitle && <CardDescription className="text-xs">{subtitle}</CardDescription>}
      </div>
      {right && <div className="shrink-0">{right}</div>}
    </ShadcnCardHeader>
  );
}

/** Kartu ringkasan angka (pola "Section Cards" resmi shadcn). */
export function StatCard({
  label,
  value,
  description,
  icon,
  iconClassName = "bg-muted text-muted-foreground",
  valueClassName,
}: {
  label: string;
  value: ReactNode;
  description?: ReactNode;
  icon?: Parameters<typeof Icon>[0]["name"];
  iconClassName?: string;
  valueClassName?: string;
}) {
  return (
    <ShadcnCard>
      <ShadcnCardHeader>
        <CardDescription>{label}</CardDescription>
        <CardTitle className={cn("text-3xl font-semibold tabular-nums", valueClassName)}>{value}</CardTitle>
        {icon && (
          <CardAction>
            <div className={cn("flex size-10 items-center justify-center rounded-lg", iconClassName)}>
              <Icon name={icon} className="size-5" />
            </div>
          </CardAction>
        )}
      </ShadcnCardHeader>
      {description && <CardContent className="text-xs text-muted-foreground">{description}</CardContent>}
    </ShadcnCard>
  );
}

export function Pill({ className = "", children }: { className?: string; children: ReactNode }) {
  return (
    <Badge variant="secondary" className={cn("h-auto rounded-full px-2.5 py-0.5", className)}>
      {children}
    </Badge>
  );
}

function BannerAction({ onClose }: { onClose?: () => void }) {
  if (!onClose) return null;
  return (
    <AlertAction>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        onClick={onClose}
        aria-label="Tutup pesan"
        className="shrink-0"
      >
        <Icon name="x" className="h-4 w-4" />
      </Button>
    </AlertAction>
  );
}

export function ErrorBanner({ message, onClose }: { message: string; onClose?: () => void }) {
  if (!message) return null;
  return (
    <Alert variant="destructive" className="mb-6">
      <CircleAlertIcon />
      <AlertDescription>{message}</AlertDescription>
      <BannerAction onClose={onClose} />
    </Alert>
  );
}

export function SuccessBanner({ message, onClose }: { message: string; onClose?: () => void }) {
  if (!message) return null;
  return (
    <Alert role="status" className="mb-6">
      <CircleCheckIcon className="text-success" />
      <AlertDescription>{message}</AlertDescription>
      <BannerAction onClose={onClose} />
    </Alert>
  );
}

export function Spinner({ label = "Memuat..." }: { label?: string }) {
  return (
    <div role="status" aria-label={label} className="flex flex-col gap-3 py-8">
      <Skeleton className="h-4 w-1/3" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-5/6" />
      <span className="sr-only">{label}</span>
    </div>
  );
}
