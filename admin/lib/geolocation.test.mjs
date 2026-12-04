// Jalankan: node --test lib/geolocation.test.mjs (Node >= 22.18)
import assert from "node:assert/strict";
import { test } from "node:test";
import { LOW_ACCURACY_M, geoErrorMessage, readPosition } from "./geolocation.ts";

test("koordinat dibulatkan 6 desimal, akurasi dalam meter", () => {
  assert.deepEqual(readPosition({ latitude: -6.20880049, longitude: 106.84559951, accuracy: 12.4 }), {
    lat: "-6.208800",
    lng: "106.845600",
    accuracy: 12,
    low: false,
  });
});

test("peringatan hanya bila akurasi melewati ambang", () => {
  const at = (accuracy) => readPosition({ latitude: 0, longitude: 0, accuracy }).low;
  assert.equal(at(LOW_ACCURACY_M), false);
  assert.equal(at(LOW_ACCURACY_M + 0.1), true);
});

test("tiap kode error punya pesan sendiri dan menyarankan input manual", () => {
  const messages = [1, 2, 3].map(geoErrorMessage);
  assert.equal(new Set(messages).size, 3);
  for (const m of messages) assert.match(m, /secara manual/);
});
