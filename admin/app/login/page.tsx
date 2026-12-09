"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, getToken, setTokens } from "@/lib/api";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Card, Button } from "@/components/ui";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  // Pesan sesi berakhir dibaca dari query (?expired=1 / ?required=1) lewat
  // window.location supaya halaman tetap bisa diprerender statis.
  const [notice, setNotice] = useState("");
  const [nextPath, setNextPath] = useState("/dashboard");

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- pemuatan data disengaja: effect memanggil loader yang menyalakan state (pola sama dengan PR #22).
    if (params.get("expired") === "1") setNotice("Sesi Anda berakhir. Silakan masuk kembali.");
    else if (params.get("required") === "1") setNotice("Silakan masuk untuk melanjutkan.");
    const next = params.get("next");
    if (next && next.startsWith("/") && !next.startsWith("/login")) setNextPath(next);
    // Sudah punya token dan tidak sedang dipaksa login ulang? langsung lanjut.
    if (!params.get("expired") && !params.get("required") && getToken()) {
      window.location.replace(next && next.startsWith("/") ? next : "/dashboard");
    }
  }, []);

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const d = await api<{ access_token: string; refresh_token?: string }>("/auth/login", {
        method: "POST",
        auth: false,
        body: JSON.stringify({ email, password }),
      });
      // Simpan access + refresh: access hanya 15 menit, refresh 30 hari.
      setTokens(d.access_token, d.refresh_token);
      router.replace(nextPath);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login gagal");
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <div className="w-full max-w-sm">
        {/* Brand */}
        <div className="mb-6 flex items-center justify-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-primary text-lg font-bold text-primary-foreground shadow-sm">
            A
          </div>
          <div className="text-left">
            <div className="text-lg font-bold leading-tight text-foreground">AbsenKilat</div>
            <div className="text-xs font-medium text-muted-foreground">Admin Dashboard</div>
          </div>
        </div>

        <Card className="p-8">
          <form onSubmit={onSubmit}>
            <h1 className="text-2xl font-bold text-foreground">Masuk</h1>
            {notice && (
              <Alert
                role="status"
                className="mt-3 rounded-xl border-warning/40 bg-warning/10 px-4 py-3 text-warning"
              >
                <AlertDescription className="text-current">{notice}</AlertDescription>
              </Alert>
            )}
            <p className="mb-6 mt-1 text-sm text-muted-foreground">
              Gunakan akun admin untuk mengakses dashboard.
            </p>

            <Label htmlFor="email" className="mb-1.5 block text-sm font-medium text-foreground">
              Email
            </Label>
            <Input
              id="email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              className="mb-4 h-10"
              placeholder="admin@absenkilat.dev"
            />

            <Label htmlFor="password" className="mb-1.5 block text-sm font-medium text-foreground">
              Kata Sandi
            </Label>
            <Input
              id="password"
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              className="mb-5 h-10"
              placeholder="••••••••"
            />

            {error && (
              <Alert variant="destructive" className="mb-4 rounded-lg border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
                <AlertDescription className="font-medium text-current">{error}</AlertDescription>
              </Alert>
            )}

            <Button
              type="submit"
              disabled={loading}
              size="lg"
              className="w-full text-sm font-semibold shadow-sm"
            >
              {loading ? "Masuk..." : "Masuk"}
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
