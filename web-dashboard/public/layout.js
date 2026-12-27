// Susunan halaman Pantau (PRD 8.1). Tanpa DOM, supaya bisa dites.
export const SIZES = [1, 2, 4, 6, 9, 12, 16];

// [kolom, baris] untuk layar mendatar dan tegak.
const SHAPES = {
  1: [[1, 1], [1, 1]], 2: [[2, 1], [1, 2]], 4: [[2, 2], [2, 2]], 6: [[3, 2], [2, 3]],
  9: [[3, 3], [3, 3]], 12: [[4, 3], [3, 4]], 16: [[4, 4], [4, 4]],
};

export function grid(size, portrait) {
  const [cols, rows] = SHAPES[size][portrait ? 1 : 0];
  return { cols, rows };
}

export const pageCount = (total, size) => Math.max(1, Math.ceil(total / size));
export const clampPage = (page, total, size) => Math.min(Math.max(page, 0), pageCount(total, size) - 1);
export const pageItems = (list, page, size) => list.slice(page * size, (page + 1) * size);
export const pageOf = (index, size) => Math.floor(index / size);

// Kamera pertama yang sedang tampak tetap tampak sesudah susunan diganti.
export const pageAfterResize = (page, from, to) => pageOf(page * from, to);

export const smaller = (size) => SIZES[SIZES.indexOf(size) - 1] ?? null;

// Dicoba berurutan. Versi _h264 diolah VPS hanya bila ada yang menonton (PRD 6.6).
export function sources(workspace, code) {
  return ['', '_h264'].flatMap((suffix) => [
    { kind: 'webrtc', url: `/webrtc/${workspace}/${code}${suffix}/whep` },
    { kind: 'hls', url: `/live/${workspace}/${code}${suffix}/index.m3u8` },
  ]);
}

// Live berhenti sesudah ditinggal sekian menit, seperti aplikasi EZVIZ; 0 berarti nyala terus.
export const IDLE_CHOICES = [[5, '5 menit'], [10, '10 menit'], [30, '30 menit'], [60, '1 jam'], [0, 'Nyala terus']];
export const idleMinutes = (saved) => (IDLE_CHOICES.some(([m]) => String(m) === saved) ? Number(saved) : 5);
export const isIdle = (touched, now, minutes) => minutes > 0 && now - touched > minutes * 60_000;
