// Aturan tampilan yang bisa dites tanpa DOM.

// Alamat RTSP EZVIZ. Kode tidak di-encode: agen dan FFmpeg memisahkannya pada '@' terakhir.
export function ezvizURLs(ip, code) {
  if (!ip.trim() || !code.trim()) return null;
  const base = `rtsp://admin:${code.trim()}@${ip.trim()}:554/h264/ch1/`;
  return { main: `${base}main/av_stream`, sub: `${base}sub/av_stream` };
}

// Alamat RTSP Hikvision / NVR untuk channel ISAPI (mis. main 101, sub 102).
export function hikvisionURLs(host, user, pass, mainID, subID = mainID + 1) {
  if (!host?.trim() || !user?.trim() || !pass || !mainID) return null;
  const base = `rtsp://${user.trim()}:${pass}@${host.trim()}:554/Streaming/Channels/`;
  return { main: `${base}${mainID}`, sub: `${base}${subID}` };
}

export function slugifyCode(name) {
  return String(name ?? '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 100);
}

// Ambil host/IP dari URL RTSP (memisahkan userinfo pada '@' terakhir karena kode boleh berisi '@').
export function rtspHost(raw) {
  if (!raw?.startsWith('rtsp://')) return '';
  const rest = raw.slice('rtsp://'.length);
  const hostport = rest.slice(rest.lastIndexOf('@') + 1).split(/[/?#]/, 1)[0];
  if (!hostport) return '';
  if (hostport.startsWith('[')) return hostport.slice(1).split(']', 1)[0];
  return hostport.split(':', 1)[0];
}

// Menebak subnet /24 awal dari kamera IPv4 privat yang sudah ada di gedung ini.
export function guessSubnet(cameras = []) {
  for (const cam of cameras) {
    const host = rtspHost(cam.rtsp_url);
    const m = host.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.\d{1,3}$/);
    if (!m) continue;
    const [a, b] = [Number(m[1]), Number(m[2])];
    if (a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)) {
      return `${m[1]}.${m[2]}.${m[3]}.0/24`;
    }
  }
  return '192.168.1.0/24';
}

// Hijau hanya bila benar-benar sedang Live atau Merekam.
// Siap live (on-demand idle) memakai abu-abu agar tidak tampak seakan sedang streaming; error memakai merah.
export function cameraStatus(camera, node) {
  if (!camera.is_active) return { text: 'Nonaktif', tone: 'off' };
  if (camera.live) return { text: 'Live', tone: 'good' };
  if (camera.live_error) return { text: 'Gagal live', tone: 'bad' };
  if (node && !node.online) {
    return camera.direct_live ? { text: 'Siap live', tone: 'off' } : { text: 'Offline', tone: 'bad' };
  }
  if (camera.recording) return { text: 'Merekam', tone: 'good' };
  if (camera.direct_live) return { text: 'Siap live', tone: 'off' };
  return { text: 'Tidak merekam', tone: 'bad' };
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
