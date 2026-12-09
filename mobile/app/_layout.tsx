import {
  PlusJakartaSans_400Regular,
  PlusJakartaSans_500Medium,
  PlusJakartaSans_600SemiBold,
  PlusJakartaSans_700Bold,
  PlusJakartaSans_800ExtraBold,
  useFonts,
} from '@expo-google-fonts/plus-jakarta-sans';
import { Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';

import { colors } from '@/src/theme';
import { installWebAlertShim } from '@/src/lib/alertShim';
import { BrandingProvider } from '@/src/branding/BrandingProvider';
import { PwaUpdatePrompt } from '@/src/components/PwaUpdatePrompt';

// react-native-web has no Alert implementation; install the shim before any
// screen mounts so "Berhasil"/"Gagal" dialogs are visible on the web build.
installWebAlertShim();

export default function RootLayout() {
  const [fontsLoaded] = useFonts({
    PlusJakartaSans_400Regular,
    PlusJakartaSans_500Medium,
    PlusJakartaSans_600SemiBold,
    PlusJakartaSans_700Bold,
    PlusJakartaSans_800ExtraBold,
  });

  if (!fontsLoaded) return null;

  return (
    <BrandingProvider>
      <PwaUpdatePrompt />
      <StatusBar style="dark" />
      <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.bg } }}>
        <Stack.Screen name="(auth)" />
        <Stack.Screen name="(tabs)" />
        <Stack.Screen
          name="detail"
          options={{
            headerShown: true,
            title: 'Detail Absen',
            headerTintColor: colors.primary,
            headerTitleStyle: { fontWeight: 'normal', color: colors.text, fontFamily: 'PlusJakartaSans_700Bold' },
            headerStyle: { backgroundColor: '#FFFFFF' },
            headerShadowVisible: false,
          }}
        />
      </Stack>
    </BrandingProvider>
  );
}
