// Jalankan: node --test lib/nav-group.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { groupAttendance, groupReports, groupSchedule } from "./nav-group.ts";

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

const schedule = (keys) =>
  groupSchedule(groupAttendance(keys.map(menu))).map((e) =>
    "group" in e ? [e.group, ...e.children.map((c) => `${c.key}:${c.label}`)] : e.item.key,
  );

test("shift dan roster menjadi satu grup Jadwal Kerja", () => {
  assert.deepEqual(schedule(["dashboard", "roster", "lokasi", "shift"]), [
    "dashboard",
    ["Jadwal Kerja", "shift:Master Shift", "roster:Roster Pegawai"],
    "lokasi",
  ]);
});

test("grup Jadwal Kerja tidak menambah menu yang tidak diizinkan", () => {
  assert.deepEqual(schedule(["roster"]), [["Jadwal Kerja", "roster:Roster Pegawai"]]);
  assert.deepEqual(schedule(["dashboard"]), ["dashboard"]);
});

test("laporan dipecah menjadi submenu, hanya bila diizinkan", () => {
  const nav = (keys) => groupReports(groupAttendance(keys.map((k) => ({ ...menu(k), href: `/${k}` }))));
  assert.deepEqual(nav(["laporan"])[0].children.map((c) => c.href), ["/laporan", "/laporan/cuti", "/laporan/lembur"]);
  assert.deepEqual(nav(["dashboard"]).map((e) => e.item.key), ["dashboard"]);
});
