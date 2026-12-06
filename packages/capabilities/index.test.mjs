import assert from 'node:assert/strict';
import { test } from 'node:test';

import { fetchCapabilities, hasCapability } from './index.ts';

test('shared provider requests and returns the additive capability snapshot', async () => {
  const snapshot = {
    portals: ['employee'],
    modules: [{ key: 'dashboard', label: 'Dashboard', href: '/', actions: ['view'] }],
    permissions: ['menu.dashboard.view'],
    features: { beta_dashboard: false },
    maintenance: false,
  };
  const calls = [];
  const result = await fetchCapabilities(async (path) => {
    calls.push(path);
    return snapshot;
  });

  assert.deepEqual(calls, ['/system/capabilities']);
  assert.deepEqual(result, snapshot);
  assert.equal(hasCapability(result, 'menu.dashboard.view'), true);
  assert.equal(hasCapability(result, 'menu.users.view'), false);
});
