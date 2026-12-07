import assert from 'node:assert/strict';
import { test } from 'node:test';

import { createEmployeeManifest, isUpdateReady } from './pwaUpdatePolicy.ts';

const defaultBranding = {
  name: 'AbsenKilat',
  app_name: 'Absen Kilat',
  theme_color: '#6366F1',
  logo_url: null,
};

test('manifest uses runtime AF-04 branding while preserving employee scope', () => {
  const manifest = createEmployeeManifest({
    name: 'Tenant One',
    app_name: 'Tenant One Attendance',
    theme_color: '#123456',
    logo_url: '/branding/logo.png',
  });
  assert.equal(manifest.name, 'Tenant One Attendance');
  assert.equal(manifest.short_name, 'Tenant One');
  assert.equal(manifest.theme_color, '#123456');
  assert.equal(manifest.scope, '/app/');
  assert.equal(manifest.start_url, '/app/');
  assert.equal(manifest.icons[0].src, '/branding/logo.png');
});

test('manifest fallback uses the configured Absen Kilat identity and icon', () => {
  const manifest = createEmployeeManifest(defaultBranding);
  assert.equal(manifest.name, 'Absen Kilat');
  assert.equal(manifest.icons[0].src, '/app/icon-512.png');
});

test('new install does not request an update prompt', () => {
  const installingWorker = { state: 'installed' };
  assert.equal(isUpdateReady(installingWorker, null), false);
});

test('installed update is promptable even when the current page is not controlled', () => {
  const activeWorker = { state: 'activated' };
  const installingWorker = { state: 'installed' };
  assert.equal(isUpdateReady(installingWorker, activeWorker), true);
});

test('non-installed and already-active workers are not promptable updates', () => {
  const activeWorker = { state: 'activated' };
  assert.equal(isUpdateReady({ state: 'installing' }, activeWorker), false);
  assert.equal(isUpdateReady(activeWorker, activeWorker), false);
});
