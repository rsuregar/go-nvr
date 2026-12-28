// Kalender rekaman: hari yang ada rekamannya berwarna, yang tidak ada tidak bisa dipilih.
import { element, button } from './ui.js';

// Kotak satu bulan ('2026-12'), Senin lebih dulu; null adalah kotak kosong di depan.
export function monthGrid(month) {
  const [y, m] = month.split('-').map(Number);
  const lead = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7;
  const count = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return [...Array(lead).fill(null), ...Array.from({ length: count }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`)];
}

export function shiftMonth(month, delta) {
  const [y, m] = month.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1 + delta, 1)).toISOString().slice(0, 7);
}

// days null berarti daftarnya belum atau tidak bisa dimuat: semua hari lampau tetap bisa dicoba.
export function dayState(date, days, today) {
  if (date > today) return 'future';
  if (!days) return 'unknown';
  return days.has(date) ? 'recorded' : 'empty';
}

const MONTH = new Intl.DateTimeFormat('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
const DATE = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'long', timeZone: 'UTC' });
const NAMES = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
const LOOK = {
  recorded: 'bg-[#24447f] font-bold text-white',
  unknown: 'border border-edge text-text',
  empty: 'border border-dashed border-muted/60 text-muted',
  future: 'text-muted/50',
};
const SAY = { recorded: 'ada rekaman', unknown: 'belum diketahui', empty: 'tidak ada rekaman', future: 'belum tiba' };

export function renderCalendar(root, { month, selected, days, today, retention, onPick, onMonth }) {
  const oldest = days ? [...days].sort()[0] ?? today : null;
  const arrow = (label, text, delta, disabled) => {
    const b = button(text, () => onMonth(shiftMonth(month, delta)), 'size-9 px-0 text-lg');
    b.setAttribute('aria-label', label);
    b.disabled = disabled;
    return b;
  };
  const head = element('div', 'flex items-center gap-2 pb-2');
  head.append(
    arrow('Bulan sebelumnya', '‹', -1, oldest !== null && month <= oldest.slice(0, 7)),
    element('strong', 'flex-1 text-center', MONTH.format(Date.parse(`${month}-01`))),
    arrow('Bulan berikutnya', '›', 1, month >= today.slice(0, 7)),
  );
  const names = element('div', 'grid grid-cols-7 gap-1 pb-1 text-center text-xs text-muted');
  names.setAttribute('aria-hidden', 'true');
  names.append(...NAMES.map((name) => element('span', '', name)));
  const grid = element('div', 'grid grid-cols-7 gap-1');
  grid.append(...monthGrid(month).map((date) => {
    if (!date) return element('span', '');
    const state = dayState(date, days, today);
    const chosen = date === selected;
    const day = element('button', `h-9 rounded-[9px] disabled:opacity-100 ${chosen ? 'bg-accent font-bold text-white ring-2 ring-white' : LOOK[state]}`, String(Number(date.slice(8))));
    day.type = 'button';
    day.dataset.date = date;
    // Hari ini selalu bisa dibuka: rekaman pertamanya mungkin belum terunggah.
    day.disabled = (state === 'empty' || state === 'future') && date !== today;
    day.setAttribute('aria-label', `${DATE.format(Date.parse(date))}, ${SAY[state]}`);
    day.setAttribute('aria-pressed', String(chosen));
    day.addEventListener('click', () => onPick(date));
    return day;
  }));
  const legend = element('div', 'flex gap-4 pt-3 text-[13px] text-soft');
  for (const [look, text] of [[LOOK.recorded, 'Ada rekaman'], [LOOK.empty, 'Tidak ada']]) {
    const item = element('span', 'flex items-center gap-2');
    item.append(element('span', `size-4 rounded-[5px] ${look}`), text);
    legend.append(item);
  }
  root.replaceChildren(head, names, grid, legend);
  if (retention) root.append(element('p', 'pt-2 text-xs text-muted', `Rekaman disimpan ${retention} hari.`));
}
