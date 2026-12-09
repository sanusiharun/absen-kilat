import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { runInNewContext } from 'node:vm';
import { test } from 'node:test';

const manifest = JSON.parse(await readFile(new URL('../../public/app/manifest.webmanifest', import.meta.url), 'utf8'));
const htmlTemplate = await readFile(new URL('../../public/index.html', import.meta.url), 'utf8');
const worker = await readFile(new URL('../../public/app/sw.js', import.meta.url), 'utf8');
const vercel = JSON.parse(await readFile(new URL('../../vercel.json', import.meta.url), 'utf8'));

test('manifest and worker stay within the employee app path', () => {
  assert.equal(manifest.scope, '/app/');
  assert.equal(manifest.start_url, '/app/');
  assert.equal(manifest.name, 'Absen Kilat');
  assert.match(worker, /APP_SCOPE = new URL\('\/app\//);
  assert.match(worker, /APP_SHELL_URL = new URL\('\/index\.html'/);
  assert.match(worker, /STATIC_PREFIXES = \[`\$\{APP_SCOPE\}_expo\/static\/`/);
  assert.ok(!worker.includes("new URL('/', self.location.origin)"));
});

test('manifest icon files match their declared sizes', async () => {
  for (const icon of manifest.icons) {
    const relativePath = icon.src.replace(/^\/app\//, 'app/');
    const bytes = await readFile(new URL(`../../public/${relativePath}`, import.meta.url));
    assert.equal(bytes.toString('ascii', 1, 4), 'PNG');
    assert.equal(bytes.readUInt32BE(16), Number(icon.sizes.split('x')[0]));
    assert.equal(bytes.readUInt32BE(20), Number(icon.sizes.split('x')[1]));
  }
});

test('initial HTML advertises install metadata before the app JavaScript runs', () => {
  assert.match(htmlTemplate, /<link rel="manifest" href="\/app\/manifest\.webmanifest"\s*\/?\s*>/);
  assert.match(htmlTemplate, /<link rel="apple-touch-icon" href="\/app\/apple-touch-icon\.png"\s*\/?\s*>/);
  assert.match(htmlTemplate, /apple-mobile-web-app-capable/);
});

test('worker only caches the generic app shell and bundled static assets', () => {
  assert.match(worker, /cache\.add\(new Request\(APP_SHELL_URL/);
  assert.match(worker, /STATIC_PREFIXES = \[`\$\{APP_SCOPE\}_expo\/static\/`, `\$\{APP_SCOPE\}assets\/`\]/);
  assert.match(worker, /if \(request\.method !== 'GET'\) return/);
  assert.match(worker, /url\.origin !== self\.location\.origin/);
  assert.ok(!worker.includes('caches.match(request.url'));
  assert.ok(!worker.includes("STATIC_PREFIXES = ['/']"));
});

test('service worker caches and serves the exported index shell for /app/ navigations', async () => {
  const listeners = new Map();
  let cachedRequest;
  const shellResponse = new Response('exported SPA shell');
  const Request = class {
    constructor(input) {
      this.url = new URL(String(input), 'https://employee.example').href;
    }
  };
  const cache = {
    add: async (request) => { cachedRequest = request; },
    match: async (key) => {
      assert.equal(key, 'https://employee.example/index.html');
      return shellResponse;
    },
  };
  runInNewContext(worker, {
    URL,
    Request,
    caches: { open: async () => cache },
    fetch: async () => new Response('network shell'),
    self: {
      location: { origin: 'https://employee.example' },
      addEventListener: (name, listener) => listeners.set(name, listener),
    },
  });

  let installPromise;
  listeners.get('install')({ waitUntil: (promise) => { installPromise = promise; } });
  await installPromise;
  assert.equal(cachedRequest.url, 'https://employee.example/index.html');

  let navigationPromise;
  listeners.get('fetch')({
    request: { method: 'GET', mode: 'navigate', url: 'https://employee.example/app/' },
    respondWith: (response) => { navigationPromise = response; },
  });
  assert.equal(await (await navigationPromise).text(), 'exported SPA shell');
});

test('service worker leaves admin, API, non-GET, and cross-origin requests untouched', () => {
  const listeners = new Map();
  runInNewContext(worker, {
    URL,
    self: {
      location: { origin: 'https://employee.example' },
      addEventListener: (name, listener) => listeners.set(name, listener),
    },
  });

  const ignoredRequests = [
    { method: 'GET', mode: 'cors', url: 'https://employee.example/admin' },
    { method: 'GET', mode: 'cors', url: 'https://employee.example/api/v1/system/branding' },
    { method: 'GET', mode: 'cors', url: 'https://employee.example/app/api/v1/attendance' },
    { method: 'POST', mode: 'cors', url: 'https://employee.example/app/assets/photo.png' },
    { method: 'GET', mode: 'cors', url: 'https://other.example/app/_expo/static/app.js' },
  ];

  for (const request of ignoredRequests) {
    let wasHandled = false;
    listeners.get('fetch')({ request, respondWith: () => { wasHandled = true; } });
    assert.equal(wasHandled, false, request.url);
  }
});

test('service worker may cache only app static bundle requests', async () => {
  const listeners = new Map();
  const cachedResponse = new Response('cached asset');
  const cache = { match: async () => cachedResponse, put: async () => {} };
  runInNewContext(worker, {
    URL,
    caches: { open: async () => cache },
    fetch: async () => new Response('network asset'),
    self: {
      location: { origin: 'https://employee.example' },
      addEventListener: (name, listener) => listeners.set(name, listener),
    },
  });

  let responsePromise;
  listeners.get('fetch')({
    request: { method: 'GET', mode: 'cors', url: 'https://employee.example/app/assets/logo.png' },
    respondWith: (response) => { responsePromise = response; },
  });
  assert.ok(responsePromise);
  assert.equal(await (await responsePromise).text(), 'cached asset');
});

test('Vercel maps app bundle URLs to Expo export output and preserves SPA routing', () => {
  assert.deepEqual(vercel.rewrites[0], {
    source: '/app/_expo/static/(.*)',
    destination: '/_expo/static/$1',
  });
  assert.ok(vercel.rewrites.some((rewrite) => rewrite.source === '/app/assets/(.*)' && rewrite.destination === '/assets/$1'));
  assert.ok(vercel.rewrites.some((rewrite) => rewrite.source === '/app/favicon.ico' && rewrite.destination === '/favicon.ico'));
  assert.deepEqual(vercel.rewrites.at(-1), { source: '/(.*)', destination: '/index.html' });
  assert.ok(vercel.headers.some(({ source }) => source === '/app/sw.js'));
});
