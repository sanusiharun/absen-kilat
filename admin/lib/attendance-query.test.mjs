// Jalankan: node --test lib/attendance-query.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { EMPTY_FILTERS, attendanceQuery, invalidRange } from "./attendance-query.ts";

test("attendanceQuery hanya mengirim filter terisi plus limit/offset", () => {
  assert.equal(attendanceQuery(EMPTY_FILTERS, 0), "limit=10&offset=0");
  assert.equal(
    attendanceQuery({ ...EMPTY_FILTERS, approval: "pending", search: "a b" }, 2),
    "approval=pending&search=a+b&limit=10&offset=20",
  );
});

test("invalidRange menolak Sampai sebelum Dari saja", () => {
  const range = (from, to) => invalidRange({ ...EMPTY_FILTERS, from, to });
  assert.equal(range("2026-01-02", "2026-01-01"), true);
  assert.equal(range("2026-01-02", "2026-01-02"), false);
  assert.equal(range("2026-01-02", ""), false);
  assert.equal(range("", "2026-01-01"), false);
});
