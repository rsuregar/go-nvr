// Halaman Pantau: kisi kamera live dengan susunan dan halaman (PRD 8.1).
import { $, api, element } from './ui.js';
import { SIZES, grid, pageCount, clampPage, pageItems, pageAfterResize, pageOf, smaller, sources, IDLE_CHOICES, idleMinutes, isIdle, failureText, byBuilding } from './layout.js';
import { playLive } from './player.js';

// Live berhenti bila ditinggal, supaya upload gedung tidak terpakai percuma. Diatur per perangkat:
// layar monitor di pos jaga bisa dibuat nyala terus.
let idleAfter = idleMinutes(localStorage.getItem('pantau.idle'));
let touched = Date.now();
let idle = false;

const portrait = matchMedia('(orientation: portrait)');
const tiles = new Map(); // id kamera -> kotak yang sedang diputar
const saved = Number(localStorage.getItem('pantau.size'));
const state = { all: [], cameras: [], building: Number(localStorage.getItem('pantau.building')) || 0, page: 0, size: SIZES.includes(saved) ? saved : 4, focus: null, shown: false };

// setCameras menerima daftar terbaru; yang tidak lagi boleh dilihat langsung berhenti.
export function setCameras(cameras) {
  state.all = cameras.filter((c) => c.is_active);
  const buildings = new Map(state.all.map((c) => [c.workspace.id, c.workspace.name]));
  $('live-building').replaceChildren(new Option('Semua gedung', 0), ...[...buildings].map(([id, name]) => new Option(name, id)));
  $('live-building').hidden = buildings.size < 2;
  choose(buildings.has(state.building) ? state.building : 0);
}

function choose(building) {
  state.building = building;
  state.cameras = byBuilding(state.all, building);
  $('live-building').value = building;
  if (!state.cameras.some((c) => c.id === state.focus)) state.focus = null;
  render();
}

export function showLive(shown) {
  if (shown && !state.shown) resume();
  state.shown = shown;
  render();
}

function resume() {
  idle = false;
  touched = Date.now();
}

export function focusCamera(id) {
  if (!state.cameras.some((c) => c.id === id) && state.all.some((c) => c.id === id)) choose(0);
  const index = state.cameras.findIndex((c) => c.id === id);
  if (index < 0) return;
  state.page = pageOf(index, state.size);
  state.focus = id;
  render();
}

function createTile(camera) {
  const el = element('div', 'relative min-h-0 min-w-0 cursor-pointer overflow-hidden rounded bg-black focus-visible:outline-2 focus-visible:outline-accent');
  el.tabIndex = 0;
  el.setAttribute('role', 'button');
  el.setAttribute('aria-label', `${camera.workspace.name} - ${camera.name}`);
  const video = element('video', 'h-full w-full object-contain');
  video.muted = true;
  video.playsInline = true;
  const bar = element('div', 'pointer-events-none absolute inset-x-0 top-0 flex justify-between gap-2 bg-black/50 px-2 py-0.5 text-xs');
  const clock = element('span', 'shrink-0 font-mono tabular-nums');
  bar.append(element('span', 'truncate', `${camera.workspace.name} - ${camera.name}`), clock);
  const message = element('p', 'pointer-events-none absolute inset-0 grid place-items-center p-3 text-center text-xs text-zinc-300');
  message.setAttribute('role', 'status');
  el.append(video, bar, message);
  const tile = { el, video, clock, zone: camera.workspace.timezone };
  el.addEventListener('click', () => focusCamera(camera.id));
  el.addEventListener('keydown', (e) => e.key === 'Enter' && focusCamera(camera.id));
  tile.stop = playLive(video, sources(camera.workspace.slug, camera.code), (now) => {
    if (now === 'jalan') message.textContent = '';
    else if (now === 'gagal') {
      const current = state.all.find((c) => c.id === camera.id) ?? camera;
      message.textContent = failureText(current, state.focus === null && smaller(state.size) !== null);
      api('/api/me').catch(() => {}); // sesi yang sudah mati membawa ke halaman masuk
    } else if (!message.textContent) message.textContent = 'Menyambung...';
  });
  return tile;
}

function visible() {
  if (!state.shown || idle || document.hidden) return [];
  if (state.focus !== null) return state.cameras.filter((c) => c.id === state.focus);
  return pageItems(state.cameras, state.page, state.size);
}

function render() {
  state.page = clampPage(state.page, state.cameras.length, state.size);
  const list = visible();
  const wanted = new Set(list.map((c) => c.id));
  // Hanya kamera yang tampak yang diputar (PRD 8.1).
  for (const [id, tile] of tiles) {
    if (wanted.has(id)) continue;
    tile.stop();
    tile.el.remove();
    tiles.delete(id);
  }
  const box = $('live-grid');
  list.forEach((camera, i) => {
    let tile = tiles.get(camera.id);
    if (!tile) tiles.set(camera.id, (tile = createTile(camera)));
    tile.video.muted = state.focus !== camera.id;
    if (box.children[i] !== tile.el) box.insertBefore(tile.el, box.children[i] ?? null);
    if (tile.video.paused) tile.video.play().catch(() => {});
  });
  const { cols, rows } = state.focus !== null ? { cols: 1, rows: 1 } : grid(state.size, portrait.matches);
  box.style.gridTemplateColumns = `repeat(${cols}, minmax(0, 1fr))`;
  box.style.gridTemplateRows = `repeat(${rows}, minmax(0, 1fr))`;
  box.hidden = !state.cameras.length || idle;
  $('live-idle').hidden = !idle;
  $('live-idle-text').textContent = `Live dihentikan: ${idleAfter} menit tanpa aktivitas.`;
  $('live-empty').hidden = !!state.cameras.length;

  const pages = pageCount(state.cameras.length, state.size);
  $('live-page').textContent = `Halaman ${state.page + 1} dari ${pages}`;
  $('live-prev').disabled = state.focus !== null || state.page === 0;
  $('live-next').disabled = state.focus !== null || state.page >= pages - 1;
  $('live-back').hidden = state.focus === null;
  for (const b of $('live-sizes').children) b.setAttribute('aria-pressed', String(Number(b.textContent) === state.size));
}

function turn(step) {
  if (state.focus !== null) return;
  state.page = clampPage(state.page + step, state.cameras.length, state.size);
  render();
}

function back() {
  state.focus = null;
  render();
}

function setSize(size) {
  state.page = pageAfterResize(state.page, state.size, size);
  state.size = size;
  state.focus = null;
  localStorage.setItem('pantau.size', size);
  render();
}

$('live-building').addEventListener('change', (e) => {
  localStorage.setItem('pantau.building', e.target.value);
  state.page = 0;
  choose(Number(e.target.value));
});
for (const size of SIZES) {
  const b = element('button', 'min-w-8 rounded border border-zinc-700 px-2 py-1 aria-pressed:bg-accent aria-pressed:text-night', String(size));
  b.type = 'button';
  b.addEventListener('click', () => setSize(size));
  $('live-sizes').append(b);
}
$('live-prev').addEventListener('click', () => turn(-1));
$('live-next').addEventListener('click', () => turn(1));
$('live-back').addEventListener('click', back);
$('live-full').addEventListener('click', () => $('live-stage').requestFullscreen?.());
$('live-grid').addEventListener('dblclick', () => (document.fullscreenElement ? document.exitFullscreen() : $('live-stage').requestFullscreen?.()));
portrait.addEventListener('change', render);

document.addEventListener('keydown', (e) => {
  if (!state.shown || e.target.closest('input, select, dialog')) return;
  if (e.key === 'ArrowLeft') turn(-1);
  else if (e.key === 'ArrowRight') turn(1);
  else if (e.key === 'Escape') back();
});

// Geser layar sentuh untuk pindah halaman.
let from = null;
$('live-grid').addEventListener('touchstart', (e) => { from = e.touches.length === 1 ? e.touches[0] : null; }, { passive: true });
$('live-grid').addEventListener('touchend', (e) => {
  if (!from) return;
  const { clientX, clientY } = e.changedTouches[0];
  const dx = clientX - from.clientX;
  if (Math.abs(dx) < 60 || Math.abs(dx) < Math.abs(clientY - from.clientY)) return;
  e.preventDefault(); // jangan dianggap ketukan pada kamera
  turn(dx < 0 ? 1 : -1);
});

for (const type of ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart']) {
  // Sesudah berhenti, hanya tombol "Lanjut menonton" yang menyalakan lagi.
  document.addEventListener(type, () => { if (!idle) touched = Date.now(); }, { passive: true, capture: true });
}
for (const [minutes, label] of IDLE_CHOICES) $('live-idle-after').append(new Option(label, minutes));
$('live-idle-after').value = idleAfter;
$('live-idle-after').addEventListener('change', (e) => {
  idleAfter = idleMinutes(e.target.value);
  localStorage.setItem('pantau.idle', idleAfter);
  resume();
  render();
});
$('live-resume').addEventListener('click', () => {
  resume();
  render();
});
// Tab yang tidak terlihat tidak perlu memutar apa pun.
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) resume();
  render();
});

setInterval(() => {
  if (state.shown && !idle && isIdle(touched, Date.now(), idleAfter)) {
    idle = true;
    render();
  }
  for (const tile of tiles.values()) {
    tile.clock.textContent = new Intl.DateTimeFormat('id-ID', { timeZone: tile.zone, timeStyle: 'medium' }).format(Date.now());
  }
}, 1000);
