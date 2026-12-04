// Jalankan: node --test lib/nav-group.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { groupAttendance } from "./nav-group.ts";

const menu = (key) => ({ key, label: key });
const shape = (keys) =>
  groupAttendance(keys.map(menu)).map((e) =>
    "group" in e ? [e.group, ...e.children.map((c) => `${c.key}:${c.label}`)] : e.item.key,
  );

test("approval menjadi submenu Absensi di posisi menu absensi", () => {
  assert.deepEqual(shape(["dashboard", "absensi", "laporan", "approval"]), [
    "dashboard",
    ["Absensi", "absensi:Riwayat", "approval:approval"],
    "laporan",
  ]);
});

test("hanya menu yang diizinkan yang tampil", () => {
  assert.deepEqual(shape(["dashboard", "approval"]), ["dashboard", ["Absensi", "approval:approval"]]);
  assert.deepEqual(shape(["dashboard", "absensi"]), ["dashboard", "absensi"]);
  assert.deepEqual(shape(["dashboard"]), ["dashboard"]);
});
