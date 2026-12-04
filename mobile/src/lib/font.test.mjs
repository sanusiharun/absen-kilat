// Run: node --experimental-strip-types --test src/lib/font.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { jakartaFamily } from './font.ts';

test('fontWeight maps to a loaded Plus Jakarta Sans family', () => {
  const cases = [
    [undefined, '400Regular'], ['normal', '400Regular'], ['300', '400Regular'],
    ['500', '500Medium'], ['600', '600SemiBold'], ['700', '700Bold'],
    ['bold', '700Bold'], [800, '800ExtraBold'], ['900', '800ExtraBold'],
  ];
  for (const [weight, suffix] of cases) {
    assert.equal(jakartaFamily(weight), `PlusJakartaSans_${suffix}`, String(weight));
  }
});
