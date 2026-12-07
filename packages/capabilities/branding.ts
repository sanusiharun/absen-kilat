export interface BrandingConfig {
  name: string;
  app_name: string;
  theme_color: string;
  logo_url: string | null;
}

export type BrandingReader = (path: string) => Promise<unknown>;

export const DEFAULT_BRANDING: BrandingConfig = {
  name: 'AbsenKilat',
  app_name: 'Absen Kilat',
  theme_color: '#6366F1',
  logo_url: null,
};

function safeThemeColor(value: unknown): string {
  return typeof value === 'string' && /^#[0-9a-f]{6}$/i.test(value)
    ? value
    : DEFAULT_BRANDING.theme_color;
}

function safeLogoUrl(value: unknown): string | null {
  if (typeof value !== 'string' || value.length === 0 || /[\\\u0000-\u001f\u007f]/.test(value)) {
    return null;
  }
  if (/^https:\/\/[^/\s]+(?:\/[^\s]*)?$/i.test(value)) return value;
  if (value.startsWith('/') && !value.startsWith('//')) return value;
  if (!value.startsWith('//') && !/^[a-z][a-z\d+.-]*:/i.test(value)) return `/${value.replace(/^\/+/, '')}`;
  return null;
}

/** Convert the public API record into the small, safe presentation contract. */
export function presentBranding(value: unknown): BrandingConfig {
  if (!value || typeof value !== 'object') return { ...DEFAULT_BRANDING };
  const input = value as Record<string, unknown>;
  return {
    name: typeof input.name === 'string' && input.name.trim() ? input.name.trim() : DEFAULT_BRANDING.name,
    app_name:
      typeof input.app_name === 'string' && input.app_name.trim()
        ? input.app_name.trim()
        : DEFAULT_BRANDING.app_name,
    theme_color: safeThemeColor(input.theme_color),
    logo_url: safeLogoUrl(input.logo_url),
  };
}

/** Public read; any network or contract failure explicitly presents defaults. */
export async function loadBranding(read: BrandingReader): Promise<BrandingConfig> {
  try {
    return presentBranding(await read('/system/branding'));
  } catch {
    return { ...DEFAULT_BRANDING };
  }
}
