import assert from 'node:assert/strict';
import { test } from 'node:test';

import { DEFAULT_BRANDING, loadBranding } from './branding.ts';

test('two installation fixtures use the same branding presentation path', async () => {
  const fixtures = [
    {
      name: 'AbsenKilat',
      app_name: 'Absen Kilat',
      theme_color: '#6366F1',
      logo_url: '/uploads/absenkilat.svg',
    },
    {
      name: 'KruHub',
      app_name: 'KruHub Staff',
      theme_color: '#127A62',
      logo_url: 'https://cdn.example.test/kruhub.png',
    },
  ];

  for (const fixture of fixtures) {
    const calls = [];
    const presented = await loadBranding(async (path) => {
      calls.push(path);
      return fixture;
    });
    assert.deepEqual(calls, ['/system/branding']);
    assert.deepEqual(presented, fixture);
  }
});

test('failed public branding read explicitly falls back to AbsenKilat defaults', async () => {
  assert.deepEqual(
    await loadBranding(async () => {
      throw new Error('offline');
    }),
    DEFAULT_BRANDING,
  );
});

test('presentation rejects unsafe theme colors and executable or protocol-relative logos', async () => {
  const result = await loadBranding(async () => ({
    name: 'Example',
    app_name: 'Example Staff',
    theme_color: 'url(javascript:alert(1))',
    logo_url: '//evil.example/logo.svg',
  }));
  assert.equal(result.theme_color, DEFAULT_BRANDING.theme_color);
  assert.equal(result.logo_url, null);
});
