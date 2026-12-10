// Jalankan: node --test lib/date-only.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { formatDateOnly, parseDateOnly } from "./date-only.ts";

test("round-trip tanpa pergeseran hari, termasuk batas bulan/tahun dan kabisat", () => {
  for (const v of ["2024-02-29", "2025-12-31", "2026-01-01", "2026-03-31", "2026-12-10"]) {
    assert.equal(formatDateOnly(parseDateOnly(v)), v);
  }
});

test("tanggal tidak valid atau kosong menjadi undefined", () => {
  for (const v of ["", undefined, "2025-02-29", "2026-13-01", "2026-1-1", "abc"]) {
    assert.equal(parseDateOnly(v), undefined);
  }
});
