// Jalankan: node --test lib/leave-period.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { leavePeriod } from "./leave-period.ts";

test("leavePeriod memakai tanggal lokal dan batas rentang inklusif", () => {
  const now = new Date(2026, 0, 5, 0, 30); // 5 Jan 00:30 waktu lokal
  assert.equal(leavePeriod("2026-01-06", "2026-01-07", now), "upcoming");
  assert.equal(leavePeriod("2026-01-05", "2026-01-07", now), "ongoing");
  assert.equal(leavePeriod("2026-01-01", "2026-01-05", now), "ongoing");
  assert.equal(leavePeriod("2026-01-01", "2026-01-04", now), "past");
});
