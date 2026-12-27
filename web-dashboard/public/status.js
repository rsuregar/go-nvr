// Aturan tampilan yang bisa dites tanpa DOM.

// Alamat RTSP EZVIZ. Kode tidak di-encode: agen dan FFmpeg memisahkannya pada '@' terakhir.
export function ezvizURLs(ip, code) {
  if (!ip.trim() || !code.trim()) return null;
  const base = `rtsp://admin:${code.trim()}@${ip.trim()}:554/h264/ch1/`;
  return { main: `${base}main/av_stream`, sub: `${base}sub/av_stream` };
}

// node hanya diketahui pengelola; penonton cukup dari tanda recording.
export function cameraStatus(camera, node) {
  if (!camera.is_active) return { text: 'Nonaktif', tone: 'off' };
  if (node && !node.online) return { text: 'STB mati', tone: 'bad' };
  return camera.recording ? { text: 'Merekam', tone: 'good' } : { text: 'Tidak merekam', tone: 'bad' };
}

export const gigabytes = (bytes) => `${(bytes / 1e9).toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })} GB`;

// Sesi web hanya membawa teks User-Agent; ringkas jadi "peramban di perangkat".
const BROWSERS = [[/Edg(e|A|iOS)?\//, 'Edge'], [/OPR\//, 'Opera'], [/Firefox\/|FxiOS\//, 'Firefox'], [/Chrome\/|CriOS\//, 'Chrome'], [/Safari\//, 'Safari']];
const SYSTEMS = [[/iPhone/, 'iPhone'], [/iPad/, 'iPad'], [/Android/, 'Android'], [/Windows/, 'Windows'], [/Mac OS X/, 'Mac'], [/Linux/, 'Linux']];
export function deviceName(raw) {
  if (!raw) return 'tanpa nama';
  if (!raw.startsWith('Mozilla/')) return raw;
  const find = (list) => list.find(([pattern]) => pattern.test(raw))?.[1];
  return [find(BROWSERS) ?? 'Peramban', find(SYSTEMS)].filter(Boolean).join(' di ');
}
