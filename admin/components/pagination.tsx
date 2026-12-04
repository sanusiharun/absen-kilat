"use client";

/* Pagination bersama untuk semua daftar admin. `page` dimulai dari 0. */

import { useState } from "react";
import { inputCls } from "@/components/ui";
import { PAGE_SIZE, clampPage, pageCount, parsePage } from "@/lib/pagination";

const btnCls =
  "rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-600 transition-colors hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800";

type Props = { page: number; total: number; onChange: (page: number) => void; disabled?: boolean };

export function Pagination({ page, total, onChange, disabled = false }: Props) {
  if (total === 0) return null;
  const count = pageCount(total);
  return (
    <nav
      aria-label="Navigasi halaman"
      className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 px-6 py-4 dark:border-slate-800"
    >
      <p className="text-sm text-slate-500 dark:text-slate-400">
        {page * PAGE_SIZE + 1}–{Math.min(total, (page + 1) * PAGE_SIZE)} dari {total} data
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => onChange(page - 1)} disabled={disabled || page <= 0} className={btnCls}>
          Sebelumnya
        </button>
        <span className="flex items-center gap-2 text-sm text-slate-600 dark:text-slate-300">
          Halaman
          <input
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
            className={`${inputCls} w-16! text-center`}
          />
          / {count}
        </span>
        <button type="button" onClick={() => onChange(page + 1)} disabled={disabled || page + 1 >= count} className={btnCls}>
          Berikutnya
        </button>
      </div>
    </nav>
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
