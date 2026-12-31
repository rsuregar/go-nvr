// Tampilan beranda mobile & panel Akun gaya aplikasi Android NETRA (hanya aktif di layar HP < 768px).
import { $, element, button, dot, showDialog } from './ui.js';
import { scopeChoices, inScope, IDLE_CHOICES } from './layout.js';

const mobileMQ = matchMedia('(max-width: 767px)');
export const isMobile = () => mobileMQ.matches;
export const onMobileChange = (fn) => mobileMQ.addEventListener('change', fn);

const OK_PATH = 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18z';
const OK_CHECK = 'M8 12l3 3 5-6';
const WARN_PATH = 'M12 4l9 16H3z';
const WARN_LINE = 'M12 10v4';
const WARN_DOT = 'M12 17v.5';

let state = {
  cameras: [],
  groups: [],
  scope: localStorage.getItem('pantau.scope') ?? '',
  query: '',
  onlyStopped: false,
  columns: localStorage.getItem('mobile.cols') === '1' ? 1 : 2,
};

let callbacks = {
  onOpenLive: () => {},
  onOpenRecordings: () => {},
  onOpenMulti: () => {},
  onOpenClip: () => {},
  onIdleChange: () => {},
};

export function configureMobile(next) {
  callbacks = { ...callbacks, ...next };
}

export function setMobileData(cameras, groups) {
  state.cameras = cameras.filter((c) => c.is_active);
  state.groups = groups;
  const choices = scopeChoices(state.cameras, state.groups);
  if (!choices.some(([key]) => key === state.scope)) state.scope = '';
  renderHome();
}

function svgPaths(paths, attrs = {}) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  for (const [k, v] of Object.entries({ viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', ...attrs })) {
    svg.setAttribute(k, v);
  }
  for (const d of paths) {
    const p = document.createElementNS(svg.namespaceURI, 'path');
    p.setAttribute('d', d);
    svg.append(p);
  }
  return svg;
}

function filteredCameras() {
  const scoped = inScope(state.cameras, state.groups, state.scope);
  const q = state.query.trim().toLowerCase();
  return scoped.filter((cam) => {
    if (state.onlyStopped && cam.recording) return false;
    if (!q) return true;
    return cam.name.toLowerCase().includes(q) || cam.workspace.name.toLowerCase().includes(q);
  });
}

function openCameraMenu(cam) {
  const list = element('div', 'flex flex-col gap-2');
  const liveBtn = button('Buka live', () => {
    dialog.close();
    callbacks.onOpenLive(cam);
  }, 'btn-primary h-11 justify-start rounded-xl px-4');
  const recBtn = button('Rekaman kamera ini', () => {
    dialog.close();
    callbacks.onOpenRecordings(cam);
  }, 'h-11 justify-start rounded-xl px-4');
  list.append(liveBtn, recBtn);
  const dialog = showDialog(cam.name, element('p', 'mb-3 text-xs text-muted', cam.workspace.name), list);
}

function makeCard(cam, showBuilding, heightClass) {
  const card = element('article', `cam-card ${heightClass}`);
  const img = element('img', `size-full object-cover ${cam.recording ? '' : 'opacity-40'}`);
  img.src = `/api/cameras/${cam.id}/snapshot`;
  img.alt = '';
  img.loading = 'lazy';
  img.decoding = 'async';
  img.addEventListener('error', () => { img.hidden = true; });
  card.append(img);

  const open = element('button', 'cam-card-scrim absolute inset-0 flex flex-col justify-end pt-6 pr-10 pb-2.5 pl-2.5 text-left');
  open.type = 'button';
  open.setAttribute('aria-label', `Buka live ${cam.workspace.name} ${cam.name}`);
  open.addEventListener('click', () => callbacks.onOpenLive(cam));

  const statusRow = element('span', 'flex items-center gap-1.5 text-[11px] text-soft');
  statusRow.append(dot(cam.recording ? 'good' : 'bad'), cam.recording ? 'Merekam' : 'Tidak merekam');
  const name = element('span', 'w-full truncate text-sm font-bold text-white', cam.name);
  open.append(statusRow, name);
  if (showBuilding) open.append(element('span', 'w-full truncate text-xs text-soft', cam.workspace.name));
  card.append(open);

  const more = element('button', 'icon-tap absolute right-0 bottom-0 text-white');
  more.type = 'button';
  more.setAttribute('aria-label', `Menu ${cam.name}`);
  more.append(svgPaths([
    'M12 3.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z',
    'M12 10.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z',
    'M12 17.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z',
  ], { width: 20, height: 20, fill: 'currentColor', stroke: 'none' }));
  more.addEventListener('click', (e) => {
    e.stopPropagation();
    openCameraMenu(cam);
  });
  card.append(more);
  return card;
}

export function renderHome() {
  const stopped = state.cameras.filter((c) => !c.recording).length;
  if (stopped === 0) state.onlyStopped = false;

  const statusBtn = $('mh-status-btn');
  statusBtn.setAttribute('aria-pressed', String(state.onlyStopped && stopped > 0));
  $('mh-status-text').textContent = stopped === 0 ? 'Semua merekam' : `${stopped} tidak merekam`;
  const icon = $('mh-status-icon');
  icon.setAttribute('class', stopped === 0 ? 'text-good' : 'text-bad');
  icon.replaceChildren(...(stopped === 0 ? [OK_PATH, OK_CHECK] : [WARN_PATH, WARN_LINE, WARN_DOT]).map((d) => {
    const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', d);
    return p;
  }));

  const choices = scopeChoices(state.cameras, state.groups);
  $('mh-scopes').replaceChildren(...choices.map(([key, name]) => {
    const tab = element('button', 'scope-tab', name);
    tab.type = 'button';
    tab.setAttribute('aria-pressed', String(key === state.scope));
    tab.addEventListener('click', () => {
      state.scope = key;
      localStorage.setItem('pantau.scope', key);
      renderHome();
    });
    return tab;
  }));

  $('mh-cols-btn').setAttribute('aria-label', state.columns === 2 ? 'Tampilkan kartu lebih besar' : 'Tampilkan lebih banyak kolom');
  const grid = $('mh-grid');
  grid.className = state.columns === 2
    ? 'grid grid-cols-2 gap-2.5 md:grid-cols-3 md:gap-3 lg:grid-cols-4'
    : 'grid grid-cols-1 gap-2.5 md:grid-cols-2 md:gap-3 lg:grid-cols-3';
  const heightClass = state.columns === 2 ? 'h-[118px] md:h-[156px] lg:h-[168px]' : 'h-[200px] md:h-[210px]';
  const showBuilding = state.scope.startsWith('g:');
  const cards = filteredCameras();
  grid.replaceChildren(...cards.map((cam) => makeCard(cam, showBuilding, heightClass)));

  const empty = $('mh-empty');
  if (cards.length === 0) {
    empty.textContent = state.cameras.length === 0
      ? 'Belum ada kamera yang bisa Anda lihat.'
      : 'Tidak ada kamera yang cocok.';
    empty.hidden = false;
  } else {
    empty.hidden = true;
  }
}

export function renderMobileAkun(me, idleMinutes) {
  $('ma-name').textContent = me.name;
  $('ma-email').textContent = me.email;
  $('ma-host').textContent = location.host;
  $('ma-manage-link').hidden = !me.can_manage;
  $('ma-idle-grid').replaceChildren(...IDLE_CHOICES.map(([minutes, label]) => {
    const b = element('button', 'pill-choice', label);
    b.type = 'button';
    b.setAttribute('aria-pressed', String(Number(idleMinutes) === Number(minutes)));
    b.addEventListener('click', () => {
      callbacks.onIdleChange(minutes);
      renderMobileAkun(me, minutes);
    });
    return b;
  }));
}

export function setMobileWatchHeader(title, subtitle = '') {
  $('mw-title').textContent = title;
  $('mw-subtitle').textContent = subtitle;
  $('mw-subtitle').hidden = !subtitle;
}

$('mh-search-toggle').addEventListener('click', () => {
  const input = $('mh-search');
  const open = input.hidden;
  input.hidden = !open;
  $('mh-search-toggle').setAttribute('aria-expanded', String(open));
  if (open) {
    input.focus();
  } else {
    input.value = '';
    state.query = '';
    renderHome();
  }
});

$('mh-search').addEventListener('input', (e) => {
  state.query = e.target.value;
  renderHome();
});

$('mh-status-btn').addEventListener('click', () => {
  const stopped = state.cameras.filter((c) => !c.recording).length;
  if (stopped === 0) return;
  state.onlyStopped = !state.onlyStopped;
  renderHome();
});

$('mh-multi-btn').addEventListener('click', () => callbacks.onOpenMulti());
$('mh-rec-btn').addEventListener('click', () => callbacks.onOpenRecordings(null));
$('mh-clip-btn').addEventListener('click', () => callbacks.onOpenClip());

$('mh-cols-btn').addEventListener('click', () => {
  state.columns = state.columns === 2 ? 1 : 2;
  localStorage.setItem('mobile.cols', String(state.columns));
  renderHome();
});
