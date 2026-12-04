"use client";

/* Pemuatan data per bagian halaman: tiap bagian punya loading dan error
 * sendiri, dan baru meminta data setelah dibuka atau terlihat. */

import { useCallback, useEffect, useRef, useState } from "react";
import { ErrorBanner, Spinner } from "@/components/ui";

/** Muat satu bagian. `key` berganti = data lama dibuang lalu dimuat ulang.
 *  Selama `enabled` belum pernah true, tidak ada request. */
export function useSection<T>(fetcher: (signal: AbortSignal) => Promise<T>, key = "", enabled = true) {
  const [opened, setOpened] = useState(enabled);
  if (enabled && !opened) setOpened(true);
  const [version, setVersion] = useState(0);
  const [state, setState] = useState<{ key: string; version: number; data?: T; error: string }>({
    key,
    version: -1,
    error: "",
  });
  const latest = useRef(fetcher);
  useEffect(() => {
    latest.current = fetcher;
  });

  useEffect(() => {
    if (!opened) return;
    const controller = new AbortController();
    latest.current(controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setState({ key, version, data, error: "" });
      },
      (err) => {
        if (controller.signal.aborted) return;
        const error = err instanceof Error ? err.message : "Gagal memuat data";
        // Gagal memuat ulang tidak mengosongkan data yang sudah tampil.
        setState((prev) => ({ key, version, data: prev.key === key ? prev.data : undefined, error }));
      },
    );
    return () => controller.abort();
  }, [opened, key, version]);

  const same = state.key === key;
  const loading = !same || state.version !== version;
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  return { data: same ? state.data : undefined, error: loading ? "" : state.error, loading, reload };
}

/** `ref` dipasang ke elemen; `visible` menjadi true (dan tetap true) begitu elemen masuk layar. */
export function useVisible() {
  const [visible, setVisible] = useState(false);
  const ref = useCallback((node: Element | null) => {
    if (!node) return;
    const observer = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      setVisible(true);
      observer.disconnect();
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, []);
  return [ref, visible] as const;
}

export function SectionError({ message, onRetry }: { message: string; onRetry: () => void }) {
  if (!message) return null;
  return (
    <div role="alert" className="px-4 pt-4">
      <ErrorBanner message={message} />
      <button
        type="button"
        onClick={onRetry}
        className="-mt-3 mb-4 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-semibold text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
      >
        Coba lagi
      </button>
    </div>
  );
}

/** Isi satu bagian: spinner sampai ada data, error + tombol ulang bila gagal.
 *  `minHeight` menahan tinggi agar bagian di bawahnya tidak dianggap terlihat saat masih memuat. */
export function Section<T>({
  state,
  minHeight = 160,
  children,
}: {
  state: { data?: T; error: string; loading: boolean; reload: () => void };
  minHeight?: number;
  children: (data: T) => React.ReactNode;
}) {
  const { data, error, loading, reload } = state;
  return (
    <>
      <SectionError message={error} onRetry={reload} />
      {data !== undefined ? (
        children(data)
      ) : loading ? (
        <div className="flex items-center justify-center" style={{ minHeight }}>
          <Spinner />
        </div>
      ) : null}
    </>
  );
}
