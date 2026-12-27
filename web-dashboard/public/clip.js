// Unduh klip kejadian: bagian tanpa DOM, supaya bisa dites.
import { instant } from './timeline.js';

export const CLIP_LENGTHS = [['30', '30 detik'], ['60', '1 menit'], ['120', '2 menit'], ['300', '5 menit']];

// Tanggal "YYYY-MM-DD" dan jam "HH:MM[:SS]" di zona gedung.
export function wallTime(date, time, timeZone) {
  const [y, m, d] = date.split('-').map(Number);
  const [h, min, s = 0] = time.split(':').map(Number);
  return instant(y, m, d, h * 3600 + min * 60 + s, timeZone);
}

export function timeOfDay(ms, timeZone) {
  return new Intl.DateTimeFormat('en-GB', { timeZone, hourCycle: 'h23', hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(ms);
}

export function clipURL(cameraId, start, seconds) {
  return `/api/cameras/${cameraId}/clip?${new URLSearchParams({ start: start.toISOString(), duration: seconds })}`;
}

export function clipName(disposition) {
  return disposition?.match(/filename="([^"]+)"/)?.[1] ?? 'klip.mp4';
}

export function clipNotice(gapSeconds) {
  if (!gapSeconds) return '';
  return `Klip diunduh. ${gapSeconds} detik di rentang itu tidak ada rekamannya, jadi klip lebih pendek.`;
}

const FAILURES = {
  no_recording: 'Tidak ada rekaman pada jam itu. Kejadian yang baru saja terjadi mungkin belum terunggah.',
  clip_busy: 'Server sedang menyusun klip lain. Coba lagi sebentar.',
  forbidden: 'Anda tidak berhak mengunduh rekaman kamera ini.',
};

export function clipFailure(code) {
  return FAILURES[code] ?? 'Klip tidak bisa dibuat. Coba lagi.';
}
