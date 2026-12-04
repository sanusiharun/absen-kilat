"use client";

import { useEffect, useRef, useState } from "react";
import { GEO_UNSUPPORTED, geoErrorMessage, readPosition } from "@/lib/geolocation";

export function GpsButton({ onPosition }: { onPosition: (lat: string, lng: string) => void }) {
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{ accuracy: number; low: boolean } | null>(null);
  const [error, setError] = useState("");
  // Callback GPS bisa tiba setelah form ditutup; hasilnya tidak boleh mengisi form lain.
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  function locate() {
    setError("");
    setResult(null);
    if (!window.isSecureContext || !navigator.geolocation) {
      setError(GEO_UNSUPPORTED);
      return;
    }
    setBusy(true);
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        if (!mounted.current) return;
        const p = readPosition(pos.coords);
        onPosition(p.lat, p.lng);
        setResult(p);
        setBusy(false);
      },
      (err) => {
        if (!mounted.current) return;
        setError(geoErrorMessage(err.code));
        setBusy(false);
      },
      { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
    );
  }

  return (
    <div>
      <button
        type="button"
        disabled={busy}
        onClick={locate}
        className="rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-100 disabled:opacity-50 dark:border-indigo-500/30 dark:bg-indigo-500/10 dark:text-indigo-400 dark:hover:bg-indigo-500/20"
      >
        {busy ? "Mengambil lokasi..." : "Gunakan lokasi saya"}
      </button>
      <div aria-live="polite" className="mt-1.5 text-xs">
        {result && (
          <p className="text-slate-600 dark:text-slate-300">Akurasi: ±{result.accuracy} meter</p>
        )}
        {result?.low && (
          <p className="mt-1 font-medium text-amber-700 dark:text-amber-400">
            Akurasi rendah (umum pada komputer tanpa GPS). Periksa koordinat sebelum menyimpan.
          </p>
        )}
        {error && <p className="font-medium text-red-700 dark:text-red-400">{error}</p>}
      </div>
    </div>
  );
}
