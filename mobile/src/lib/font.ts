// Each Plus Jakarta Sans weight is a separate font family, so fontWeight has to
// be translated into a family name (see app/_layout.tsx for the loaded weights).
export function jakartaFamily(weight: string | number = 400): string {
  const w = weight === 'bold' ? 700 : Number(weight) || 400;
  if (w >= 800) return 'PlusJakartaSans_800ExtraBold';
  if (w >= 700) return 'PlusJakartaSans_700Bold';
  if (w >= 600) return 'PlusJakartaSans_600SemiBold';
  if (w >= 500) return 'PlusJakartaSans_500Medium';
  return 'PlusJakartaSans_400Regular';
}
