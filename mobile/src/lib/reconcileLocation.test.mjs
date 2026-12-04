// node --experimental-strip-types --test src/lib/reconcileLocation.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { reconcileLocation } from './reconcileLocation.ts';

const active = [{ id: 'a', name: 'Kantor Baru', type: 'field' }];

test('pilihan aktif memakai data terbaru', () => {
  assert.deepEqual(reconcileLocation({ id: 'a', name: 'Lama', type: 'office' }, active), active[0]);
});

test('pilihan yang sudah tidak aktif atau kosong menjadi null', () => {
  assert.equal(reconcileLocation({ id: 'x' }, active), null);
  assert.equal(reconcileLocation({ id: 'a' }, []), null);
  assert.equal(reconcileLocation(null, active), null);
});
