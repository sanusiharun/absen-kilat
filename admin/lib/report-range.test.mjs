// Jalankan: node --test lib/report-range.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { rangeDays, rangeError, reportQuery } from "./report-range.ts";

test("reportQuery mengirim days atau from/to", () => {
  assert.equal(reportQuery({ days: 14 }), "days=14");
  assert.equal(reportQuery({ from: "2026-05-01", to: "2026-05-31" }), "from=2026-05-01&to=2026-05-31");
});

test("rangeError: maksimal 31 hari inklusif dan akhir tidak sebelum mulai", () => {
  assert.equal(rangeDays("2026-05-01", "2026-05-31"), 31);
  assert.equal(rangeError("2026-05-01", "2026-05-31"), "");
  assert.equal(rangeError("2026-05-01", "2026-05-01"), "");
  assert.match(rangeError("2026-05-01", "2026-06-01"), /maksimal 31 hari/);
  assert.match(rangeError("2026-05-02", "2026-05-01"), /tidak boleh sebelum/);
  assert.match(rangeError("", "2026-05-01"), /Isi tanggal/);
});
