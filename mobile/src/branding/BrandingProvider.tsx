import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';

import { api } from '@/src/api/client';
import { DEFAULT_BRANDING, loadBranding, type BrandingConfig } from '@absenkilat/capabilities';

const BrandingContext = createContext<BrandingConfig>(DEFAULT_BRANDING);

export function BrandingProvider({ children }: { children: ReactNode }) {
  const [branding, setBranding] = useState(DEFAULT_BRANDING);

  useEffect(() => {
    let active = true;
    loadBranding((path) => api.get<unknown>(path, { auth: false })).then((value) => {
      if (active) setBranding(value);
    });
    return () => {
      active = false;
    };
  }, []);

  return <BrandingContext.Provider value={branding}>{children}</BrandingContext.Provider>;
}

export function useBranding(): BrandingConfig {
  return useContext(BrandingContext);
}
