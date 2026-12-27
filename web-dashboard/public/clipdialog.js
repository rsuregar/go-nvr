// Dialog "Unduh klip", dipakai halaman Pantau dan Rekaman.
import { element, formDialog, sessionExpired } from './ui.js';
import { CLIP_LENGTHS, wallTime, timeOfDay, clipURL, clipName, clipNotice, clipFailure } from './clip.js';

export const dateIn = (timeZone, ms) => new Intl.DateTimeFormat('en-CA', { timeZone }).format(ms);

export function saveFile(blob, name) {
  const link = element('a', '');
  link.href = URL.createObjectURL(blob);
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}

// camera: {id, workspace: {timezone}}. atMs: saat awal yang ditawarkan.
export function openClip({ id, workspace }, atMs, notify) {
  const zone = workspace.timezone;
  const date = dateIn(zone, atMs);
  formDialog('Unduh klip', [
    { name: 'time', label: 'Mulai jam', type: 'time', step: 1, value: timeOfDay(atMs, zone), required: true },
    { name: 'length', label: 'Lama', options: CLIP_LENGTHS, value: '60', hint: 'Klip bisa mulai beberapa detik lebih awal dari jam yang dipilih.' },
  ], async ({ time, length }) => {
    const res = await fetch(clipURL(id, wallTime(date, time, zone), length), { credentials: 'same-origin' }).catch(() => null);
    if (res?.status === 401) throw sessionExpired();
    if (!res?.ok) throw new Error(clipFailure((await res?.json().catch(() => null))?.error));
    saveFile(await res.blob(), clipName(res.headers.get('Content-Disposition')));
    const notice = clipNotice(res.headers.get('X-Clip-Gap-Seconds'));
    if (notice) notify(notice);
  }, { action: 'Unduh' });
}
