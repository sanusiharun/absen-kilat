// ponytail: ambang tetap untuk semua lokasi; bandingkan dengan radius lokasi bila perlu.
export const LOW_ACCURACY_M = 50;

export const GEO_UNSUPPORTED =
  "Browser ini tidak mendukung lokasi perangkat, atau halaman tidak dibuka lewat HTTPS. Isi latitude dan longitude secara manual.";

export function readPosition(c: { latitude: number; longitude: number; accuracy: number }) {
  return {
    lat: c.latitude.toFixed(6),
    lng: c.longitude.toFixed(6),
    accuracy: Math.round(c.accuracy),
    low: c.accuracy > LOW_ACCURACY_M,
  };
}

// Kode GeolocationPositionError: 1 izin ditolak, 2 posisi tidak tersedia, 3 timeout.
export function geoErrorMessage(code: number) {
  const cause =
    code === 1 ? "Izin lokasi ditolak." : code === 3 ? "Waktu pengambilan lokasi habis." : "Lokasi perangkat tidak tersedia.";
  return `${cause} Isi latitude dan longitude secara manual, atau coba lagi.`;
}
