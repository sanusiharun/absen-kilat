import { useEffect, useRef, useState } from 'react';
import { Platform, Pressable, StyleSheet, View } from 'react-native';

import { Text } from '@/src/components/Text';
import { useBranding } from '@/src/branding/BrandingProvider';
import { createEmployeeManifest, isUpdateReady } from '@/src/lib/pwaUpdatePolicy';
import { colors } from '@/src/theme';

type ServiceWorkerRegistrationWithWaiting = ServiceWorkerRegistration & {
  waiting: ServiceWorker | null;
};

export function PwaUpdatePrompt() {
  const [waitingWorker, setWaitingWorker] = useState<ServiceWorker | null>(null);
  const reloadAfterUpdate = useRef(false);
  const branding = useBranding();

  useEffect(() => {
    if (Platform.OS !== 'web' || typeof document === 'undefined') return;

    document.title = branding.app_name;
    const themeColor = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
    if (themeColor) themeColor.content = branding.theme_color;
    const appleTitle = document.querySelector<HTMLMetaElement>('meta[name="apple-mobile-web-app-title"]');
    if (appleTitle) appleTitle.content = branding.app_name;
    const appleIcon = document.querySelector<HTMLLinkElement>('link[rel="apple-touch-icon"]');
    if (appleIcon && branding.logo_url) appleIcon.href = branding.logo_url;

    const manifestLink = document.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    if (!manifestLink) return;
    const manifest = createEmployeeManifest(branding);
    const manifestBlob = new Blob([JSON.stringify(manifest)], { type: 'application/manifest+json' });
    const manifestUrl = URL.createObjectURL(manifestBlob);
    manifestLink.href = manifestUrl;

    return () => URL.revokeObjectURL(manifestUrl);
  }, [branding]);

  useEffect(() => {
    if (Platform.OS !== 'web' || typeof navigator === 'undefined' || !('serviceWorker' in navigator)) {
      return;
    }

    let active = true;
    let registration: ServiceWorkerRegistrationWithWaiting | undefined;

    const watchInstallingWorker = (worker: ServiceWorker | null) => {
      worker?.addEventListener('statechange', () => {
        if (active && isUpdateReady(worker, registration?.active ?? null)) {
          setWaitingWorker(worker);
        }
      });
    };

    navigator.serviceWorker
      .register('/app/sw.js', { scope: '/app/' })
      .then((value) => {
        if (!active) return;
        registration = value as ServiceWorkerRegistrationWithWaiting;
        if (registration.waiting) setWaitingWorker(registration.waiting);

        registration.addEventListener('updatefound', () => watchInstallingWorker(registration?.installing ?? null));
        watchInstallingWorker(registration.installing);
      })
      .catch(() => {
        // PWA support is an enhancement; the app remains usable when registration fails.
      });

    const onControllerChange = () => {
      if (reloadAfterUpdate.current) window.location.reload();
    };
    navigator.serviceWorker.addEventListener('controllerchange', onControllerChange);

    return () => {
      active = false;
      navigator.serviceWorker.removeEventListener('controllerchange', onControllerChange);
    };
  }, []);

  if (Platform.OS !== 'web' || !waitingWorker) return null;

  return (
    <View accessibilityRole="alert" style={styles.container}>
      <Text style={styles.message}>Versi baru {branding.app_name} tersedia.</Text>
      <Pressable
        accessibilityRole="button"
        onPress={() => {
          reloadAfterUpdate.current = true;
          waitingWorker.postMessage({ type: 'SKIP_WAITING' });
        }}
        style={styles.button}
      >
        <Text style={styles.buttonText}>Muat ulang</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    alignItems: 'center',
    backgroundColor: '#FFFFFF',
    borderColor: '#D8E1EE',
    borderRadius: 12,
    borderWidth: 1,
    bottom: 16,
    elevation: 8,
    flexDirection: 'row',
    gap: 12,
    left: 16,
    padding: 12,
    position: 'absolute',
    right: 16,
    zIndex: 1000,
  },
  message: { color: colors.text, flex: 1 },
  button: { backgroundColor: colors.primary, borderRadius: 8, paddingHorizontal: 12, paddingVertical: 8 },
  buttonText: { color: '#FFFFFF', fontWeight: '700' },
});
