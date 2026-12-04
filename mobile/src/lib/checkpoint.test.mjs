// TZ=Asia/Jakarta node --experimental-strip-types --test src/lib/checkpoint.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { checkpointDates, checkpointPayload, validateCheckpoint } from './checkpoint.ts';

const now = new Date(2026, 2, 3, 0, 30); // 3 Maret, lewat tengah malam
const ok = { date: '2026-03-03', checkIn: '08:00', checkOut: '17:00', reason: 'lupa absen pagi' };

test('rentang tanggal: hari ini sampai mundur 7 hari, lintas bulan', () => {
  const dates = checkpointDates(now);
  assert.equal(dates.length, 8);
  assert.equal(dates[0], '2026-03-03');
  assert.equal(dates[7], '2026-02-24');
});

test('validasi tanggal, jam, urutan, dan alasan', () => {
  assert.equal(validateCheckpoint(ok, now), null);
  assert.equal(validateCheckpoint({ ...ok, date: '2026-02-24' }, now), null);
  for (const bad of [
    { date: '2026-03-04' },
    { date: '2026-02-23' },
    { checkIn: '' },
    { checkIn: '8:00' },
    { checkOut: '24:00' },
    { checkOut: '08:00' },
    { checkOut: '07:59' },
    { reason: '   pendek    ' },
  ]) {
    assert.ok(validateCheckpoint({ ...ok, ...bad }, now), JSON.stringify(bad));
  }
});

test('payload memakai waktu lokal dan alasan di-trim', () => {
  const p = checkpointPayload({ ...ok, reason: '  lupa absen pagi ' });
  assert.equal(p.date, '2026-03-03');
  assert.equal(p.reason, 'lupa absen pagi');
  assert.equal(new Date(p.check_in_at).getTime(), new Date(2026, 2, 3, 8).getTime());
  assert.equal(new Date(p.check_out_at).getTime(), new Date(2026, 2, 3, 17).getTime());
});
