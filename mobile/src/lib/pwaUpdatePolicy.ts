export type PwaBranding = {
  name: string;
  app_name: string;
  theme_color: string;
  logo_url: string | null;
};

export type EmployeeManifest = {
  id: '/app/';
  name: string;
  short_name: string;
  description: string;
  start_url: '/app/';
  scope: '/app/';
  display: 'standalone';
  background_color: '#FFFFFF';
  theme_color: string;
  icons: Array<{ src: string; sizes: string; type?: string; purpose: 'any' }>;
};

export function createEmployeeManifest(branding: PwaBranding): EmployeeManifest {
  const appName = branding.app_name.trim() || 'Absen Kilat';
  const shortName = branding.name.trim() || appName;
  const logo = branding.logo_url?.trim();

  return {
    id: '/app/',
    name: appName,
    short_name: shortName,
    description: `${appName} employee attendance app`,
    start_url: '/app/',
    scope: '/app/',
    display: 'standalone',
    background_color: '#FFFFFF',
    theme_color: branding.theme_color,
    icons: [
      logo
        ? { src: logo, sizes: 'any', purpose: 'any' }
        : { src: '/app/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
    ],
  };
}

export function isUpdateReady(
  installingWorker: Pick<ServiceWorker, 'state'> | null,
  activeWorker: ServiceWorker | null,
): boolean {
  return installingWorker?.state === 'installed' && activeWorker !== null && activeWorker !== installingWorker;
}
