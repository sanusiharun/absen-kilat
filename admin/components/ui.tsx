"use client";

/* KruHub domain adapters over the installed shadcn/ui primitives. */

import type { ReactNode } from "react";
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
  CardDescription,
  CardHeader as ShadcnCardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Empty as ShadcnEmpty,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty";
import { Spinner as ShadcnSpinner } from "@/components/ui/spinner";

export { Button };

export function Avatar({ name, src, size }: { name: string; src?: string; size: string }) {
  const resolved = mediaURL(src);
  return (
    <ShadcnAvatar className={cn(size, "shrink-0 ring-2 ring-white dark:ring-slate-800")}>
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

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <ShadcnCard
      className={cn(
        "rounded-2xl border-0 bg-card py-0 text-card-foreground shadow-sm ring-1 ring-border/70",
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

export function Pill({ className = "", children }: { className?: string; children: ReactNode }) {
  return (
    <Badge variant="secondary" className={cn("h-auto rounded-full px-2.5 py-0.5", className)}>
      {children}
    </Badge>
  );
}

export function LegendRow({ items }: { items: { label: string; color: string; value?: number }[] }) {
  return (
    <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1">
      {items.map((it) => (
        <span key={it.label} className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <span className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: it.color }} />
          {it.label}
          {it.value !== undefined && (
            <span className="font-semibold text-foreground">{it.value}</span>
          )}
        </span>
      ))}
    </div>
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
    <Alert
      variant="destructive"
      className="mb-6 flex items-start justify-between gap-3 rounded-xl border-destructive/30 bg-destructive/10 px-4 py-3 font-medium text-destructive"
    >
      <AlertDescription className="font-medium text-current">{message}</AlertDescription>
      <BannerAction onClose={onClose} />
    </Alert>
  );
}

export function SuccessBanner({ message, onClose }: { message: string; onClose?: () => void }) {
  if (!message) return null;
  return (
    <Alert
      role="status"
      variant="default"
      className="mb-6 flex items-start justify-between gap-3 rounded-xl border-success/30 bg-success/10 px-4 py-3 font-medium text-success"
    >
      <AlertDescription className="font-medium text-current">{message}</AlertDescription>
      <BannerAction onClose={onClose} />
    </Alert>
  );
}

export function Spinner({ label = "Memuat..." }: { label?: string }) {
  return (
    <div
      role="status"
      aria-label={label}
      className="flex items-center justify-center gap-2 py-10 text-sm text-muted-foreground"
    >
      <ShadcnSpinner aria-hidden="true" className="size-4 text-primary" />
      <span>{label}</span>
    </div>
  );
}

/* Compatibility classes preserve existing field styling on shadcn controls. */
export const inputCls =
  "w-full rounded-lg border border-input bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground focus-visible:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50";
