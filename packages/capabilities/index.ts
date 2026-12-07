export interface CapabilityModule {
  key: string;
  label: string;
  href: string;
  actions: string[];
}

/** Additive response data from GET /api/v1/system/capabilities. */
export interface CapabilitySnapshot {
  portals: string[];
  modules: CapabilityModule[];
  permissions: string[];
  features: Record<string, boolean>;
  maintenance: boolean;
}

export type CapabilityReader = (path: string) => Promise<CapabilitySnapshot>;

/** Read capability data through the consuming client's authenticated API client. */
export function fetchCapabilities(read: CapabilityReader): Promise<CapabilitySnapshot> {
	return read('/system/capabilities');
}

/** Client-side convenience only; the server remains responsible for authorization. */
export function hasCapability(snapshot: CapabilitySnapshot, permission: string): boolean {
  return snapshot.permissions.includes(permission);
}

export { DEFAULT_BRANDING, loadBranding, presentBranding } from './branding.ts';
export type { BrandingConfig, BrandingReader } from './branding.ts';
