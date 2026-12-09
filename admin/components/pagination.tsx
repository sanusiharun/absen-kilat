"use client";

/* Pagination bersama untuk semua daftar admin. `page` dimulai dari 0. */

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Pagination as ShadcnPagination,
  PaginationContent,
  PaginationItem,
} from "@/components/ui/pagination";
import { PAGE_SIZE, clampPage, pageCount, parsePage } from "@/lib/pagination";

type Props = { page: number; total: number; onChange: (page: number) => void; disabled?: boolean };

export function Pagination({ page, total, onChange, disabled = false }: Props) {
  if (total === 0) return null;
  const count = pageCount(total);
  return (
    <ShadcnPagination
      aria-label="Navigasi halaman"
      className="mx-0 w-full justify-start border-t border-border px-6 py-4"
    >
      <PaginationContent className="w-full flex-wrap justify-between gap-3">
        <PaginationItem className="text-sm text-muted-foreground">
          {page * PAGE_SIZE + 1}–{Math.min(total, (page + 1) * PAGE_SIZE)} dari {total} data
        </PaginationItem>
        <PaginationItem className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => onChange(page - 1)}
            disabled={disabled || page <= 0}
          >
            Sebelumnya
          </Button>
          <span className="flex items-center gap-2 text-sm text-muted-foreground">
            Halaman
            <Input
              key={page}
              type="text"
              inputMode="numeric"
              aria-label="Nomor halaman, tekan Enter untuk pindah"
              defaultValue={page + 1}
              disabled={disabled}
              onKeyDown={(e) => {
                if (e.key !== "Enter") return;
                e.preventDefault();
                const next = parsePage(e.currentTarget.value, total);
                e.currentTarget.value = String((next ?? page) + 1);
                if (next !== null && next !== page) onChange(next);
              }}
              className="h-8 w-16 text-center"
            />
            / {count}
          </span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => onChange(page + 1)}
            disabled={disabled || page + 1 >= count}
          >
            Berikutnya
          </Button>
        </PaginationItem>
      </PaginationContent>
    </ShadcnPagination>
  );
}

/** Pagination di sisi klien untuk daftar yang sudah dimuat utuh.
 *  Perubahan `filterKey` mengembalikan ke halaman pertama. */
export function usePaged<T>(items: T[], filterKey = "") {
  const [state, setState] = useState({ key: filterKey, page: 0 });
  if (state.key !== filterKey) setState({ key: filterKey, page: 0 });
  const page = clampPage(state.key === filterKey ? state.page : 0, items.length);
  const start = page * PAGE_SIZE;
  return {
    rows: items.slice(start, start + PAGE_SIZE),
    start,
    pager: { page, total: items.length, onChange: (p: number) => setState({ key: filterKey, page: p }) },
  };
}
