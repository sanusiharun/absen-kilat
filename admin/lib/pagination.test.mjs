// Jalankan: node --test lib/pagination.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { PAGE_SIZE, clampPage, pageCount, parsePage } from "./pagination.ts";

test("default 10 baris per halaman", () => {
  assert.equal(PAGE_SIZE, 10);
  assert.equal(pageCount(0), 1);
  assert.equal(pageCount(10), 1);
  assert.equal(pageCount(11), 2);
});

test("nomor di luar rentang dikoreksi ke halaman terdekat", () => {
  assert.equal(clampPage(-3, 25), 0);
  assert.equal(clampPage(9, 25), 2);
  assert.equal(parsePage("0", 25), 0);
  assert.equal(parsePage("99", 25), 2);
  assert.equal(parsePage("2", 25), 1);
  assert.equal(parsePage("", 25), null);
  assert.equal(parsePage("1.5", 25), null);
});
