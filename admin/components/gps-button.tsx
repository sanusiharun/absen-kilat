"use client";

import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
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
      <Button
        type="button"
        disabled={busy}
        onClick={locate}
        variant="outline"
        size="sm"
        className="border-primary/30 bg-primary/5 text-primary hover:bg-primary/10"
      >
        {busy ? "Mengambil lokasi..." : "Gunakan lokasi saya"}
      </Button>
      <div aria-live="polite" className="mt-1.5 text-xs">
        {result && (
          <p className="text-muted-foreground">Akurasi: ±{result.accuracy} meter</p>
        )}
        {result?.low && (
          <p className="mt-1 font-medium text-warning">
            Akurasi rendah (umum pada komputer tanpa GPS). Periksa koordinat sebelum menyimpan.
          </p>
        )}
        {error && <p className="font-medium text-destructive">{error}</p>}
      </div>
    </div>
  );
}
