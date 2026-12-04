// node --experimental-strip-types --test src/lib/photoRequired.test.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { isPhotoRequiredError } from './photoRequired.ts';

const service = readFileSync(
  new URL('../../../backend/internal/service/attendance_service.go', import.meta.url),
  'utf8',
);

test('mengenali ErrPhotoRequired dari backend', () => {
  const [, message] = service.match(/ErrPhotoRequired = pkgerrors\.Validation\("photo", "([^"]+)"\)/);
  assert.ok(isPhotoRequiredError(new Error(`validation error: field "photo" — ${message}`)));
});

test('mengabaikan error lain', () => {
  assert.equal(isPhotoRequiredError(new Error('already checked in today')), false);
  assert.equal(isPhotoRequiredError('foto wajib untuk lokasi ini'), false);
});
