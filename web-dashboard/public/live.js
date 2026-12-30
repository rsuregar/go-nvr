// Halaman Pantau dan Multikamera: kisi kamera live dan panel kamera terpilih.
import { $, api, element, button, dot } from './ui.js';
import { SIZES, grid, pageCount, clampPage, pageItems, pageAfterResize, pageOf, smaller, savedSize, tileKey, sources, IDLE_CHOICES, idleMinutes, isIdle, failureText, inScope, scopeChoices } from './layout.js';
import { layout, hourWindow } from './timeline.js';
import { openClip, dateIn, saveFile } from './clipdialog.js';
import { markSelected } from './sidebar.js';
import { playLive } from './player.js';

// Live berhenti bila ditinggal, supaya upload gedung tidak terpakai percuma. Diatur per perangkat:
// layar monitor di pos jaga bisa dibuat nyala terus.
let idleAfter = idleMinutes(localStorage.getItem('pantau.idle'));
let touched = Date.now();
let idle = false;

const MODES = { pantau: { size: 6, title: 'Pantau kamera' }, multi: { size: 16, title: 'Multikamera' } };
const HOURS = 6;
const POOL_MAX = 16;      // simpan maks. 16 stream hangat saat pindah tab filter
const POOL_TTL = 120_000; // tutup otomatis stream tersembunyi setelah 2 menit
const portrait = matchMedia('(orientation: portrait)');
const tiles = new Map(); // id kamera -> { ..., hiddenAt }
const state = {
  all: [], cameras: [], groups: [], choices: [], scope: localStorage.getItem('pantau.scope') ?? '',
  mode: null, page: 0, size: MODES.pantau.size, focus: null, selected: null, held: null,
};
let openRecording = () => {};
export const handleOpenRecording = (fn) => { openRecording = fn; };
export const selectedCamera = () => state.all.find((c) => c.id === state.selected) ?? null;

// setCameras menerima daftar terbaru; yang tidak lagi boleh dilihat langsung berhenti.
export function setCameras(cameras, groups) {
  state.all = cameras.filter((c) => c.is_active);
  state.groups = groups;
  state.choices = scopeChoices(state.all, groups);
  $('live-scopes').replaceChildren(...state.choices.map(([scope, name]) => {
    const chip = element('button', 'chip', name);
    chip.type = 'button';
    chip.dataset.scope = scope;
    chip.addEventListener('click', () => {
      localStorage.setItem('pantau.scope', scope);
      state.page = 0;
      say('');
      choose(scope);
    });
    return chip;
  }));
  choose(state.choices.some(([scope]) => scope === state.scope) ? state.scope : '');
}

function choose(scope) {
  state.scope = scope;
  state.cameras = inScope(state.all, state.groups, scope);
  if (!state.cameras.some((c) => c.id === state.focus)) state.focus = null;
  render();
}

// showLive(mode): 'pantau', 'multi', atau null bila halaman lain yang tampil.
export function showLive(mode) {
  if (mode && mode !== state.mode) {
    state.size = savedSize(localStorage.getItem(`${mode}.size`), MODES[mode].size);
    state.page = 0;
    state.focus = null;
    state.held = null;
    $('live-title').textContent = MODES[mode].title;
    say('');
    resume();
  }
  state.mode = mode;
  render();
}

function resume() {
  idle = false;
  touched = Date.now();
}

let notice = '';
function say(text) {
  notice = text;
  showMessage();
}

function showMessage() {
  const chosen = state.scope && state.choices.find(([scope]) => scope === state.scope)?.[1];
  $('live-message').textContent = notice || `${chosen || 'Semua gedung'} · ${state.cameras.length} kamera`;
}

// focusCamera menampilkan kamera itu di halamannya dan memilihnya.
export function focusCamera(id) {
  if (!state.cameras.some((c) => c.id === id) && state.all.some((c) => c.id === id)) choose('');
  const index = state.cameras.findIndex((c) => c.id === id);
  if (index < 0) return;
  state.page = pageOf(index, state.size);
  if (state.focus !== null) state.focus = id;
  state.selected = id;
  state.held = null;
  render();
}

function select(id) {
  if (state.selected === id) return;
  state.selected = id;
  state.held = null;
  say('');
  render();
}

function toggleFocus(id) {
  state.focus = state.focus === id ? null : id;
  state.selected = id;
  state.held = null;
  render();
}

function snapshot(camera, video) {
  const label = `${camera.workspace.name} / ${camera.name}`;
  if (!video.videoWidth) return say(`Gambar ${label} belum tersedia`);
  const canvas = element('canvas', '');
  canvas.width = video.videoWidth;
  canvas.height = video.videoHeight;
  canvas.getContext('2d').drawImage(video, 0, 0);
  const stamp = new Intl.DateTimeFormat('sv-SE', { timeZone: camera.workspace.timezone, dateStyle: 'short', timeStyle: 'medium' })
    .format(Date.now()).replace(/[-:]/g, '').replace(' ', '-');
  canvas.toBlob((blob) => {
    if (!blob) return say(`Gambar ${label} gagal diambil`);
    saveFile(blob, `${camera.workspace.slug}-${camera.code}-${stamp}.jpg`);
    say(`Gambar ${label} disimpan`);
  }, 'image/jpeg', 0.92);
}

const ICONS = {
  photo: ['M4 8h3l2-3h6l2 3h3v11H4z', 'M12 16.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7'],
  full: ['M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5'],
};

function iconButton(paths, label, onClick, className = '') {
  const b = element('button', `icon-btn ${className}`);
  b.type = 'button';
  b.setAttribute('aria-label', label);
  b.title = label;
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  for (const [k, v] of Object.entries({ width: 16, height: 16, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'aria-hidden': true })) svg.setAttribute(k, v);
  for (const d of paths) {
    const path = document.createElementNS(svg.namespaceURI, 'path');
    path.setAttribute('d', d);
    svg.append(path);
  }
  b.append(svg);
  b.addEventListener('click', onClick);
  return b;
}

function createTile(camera) {
  const label = `${camera.workspace.name} / ${camera.name}`;
  const el = element('div', 'group @container panel flex min-h-0 min-w-0 flex-col overflow-hidden rounded-xl border border-line/80 transition-colors duration-150 data-selected:border-accent data-selected:ring-2 data-selected:ring-accent');
  el.dataset.cameraId = String(camera.id);
  const head = element('div', 'flex h-[38px] min-w-0 shrink-0 items-center gap-1.5 pr-1 pl-2.5 in-data-compact:h-8');
  const status = dot('good');
  const title = element('span', 'min-w-0 flex-1 truncate font-semibold in-data-compact:text-[11px]');
  title.title = label;
  // Di kotak sempit nama kameranya yang penting.
  title.append(element('span', 'max-sm:hidden', `${camera.workspace.name} / `), camera.name);
  const video = element('video', 'absolute inset-0 size-full object-contain');
  video.muted = true;
  video.playsInline = true;
  head.append(status, title);
  if (camera.can_download) head.append(iconButton(ICONS.photo, `Ambil gambar ${label}`, () => snapshot(camera, video), 'in-data-compact:hidden @max-[10rem]:hidden'));
  const full = iconButton(ICONS.full, `Layar penuh ${label}`, () => toggleFocus(camera.id), '@max-[10rem]:hidden');
  head.append(full);
  const screen = element('div', 'relative min-h-0 flex-1 cursor-pointer overflow-hidden bg-[#0b0d10]');
  screen.tabIndex = 0;
  screen.setAttribute('role', 'button');
  screen.setAttribute('aria-label', `Pilih ${label}`);
  const badge = element('span', 'absolute top-2 right-2 flex items-center gap-1.5 rounded-full bg-black/70 px-2 py-0.5 text-[11px] @max-[10rem]:hidden');
  badge.append(element('span', 'size-[7px] rounded-full bg-[#ff4d4d]'), 'Live');
  badge.hidden = true;
  const clock = element('span', 'pointer-events-none absolute right-2 bottom-1.5 rounded bg-black/70 px-1.5 font-mono text-[11px] tabular-nums @max-[10rem]:hidden');
  const message = element('p', 'pointer-events-none absolute inset-0 grid place-items-center p-3 text-center text-xs text-soft empty:hidden @max-[10rem]:p-1');
  message.setAttribute('role', 'status');
  screen.append(video, badge, clock, message);
  // Kotak sempit tidak punya tombol layar penuh: ketukan kedua membukanya.
  const open = () => (state.selected === camera.id && !full.offsetWidth ? toggleFocus(camera.id) : select(camera.id));
  screen.addEventListener('click', open);
  screen.addEventListener('keydown', (e) => e.key === 'Enter' && open());
  el.append(head, screen);

  const tile = { el, screen, video, clock, status, zone: camera.workspace.timezone, key: tileKey(camera) };
  // Di kotak sempit dipakai kalimat pendek supaya tidak bertumpuk.
  const say = (text, short = text) => message.replaceChildren(...(text
    ? [element('span', '@max-[10rem]:hidden', text), element('span', 'hidden @max-[10rem]:inline', short)] : []));
  tile.stop = playLive(video, sources(camera.workspace.slug, camera.code), (now) => {
    badge.hidden = now !== 'jalan';
    if (now === 'jalan') say('');
    else if (now === 'gagal') {
      const current = state.all.find((c) => c.id === camera.id) ?? camera;
      say(failureText(current, state.focus === null && smaller(state.size) !== null), current.recording ? 'Tak tampil' : 'Tidak merekam');
      api('/api/me').catch(() => {}); // sesi yang sudah mati membawa ke halaman masuk
    } else if (!message.textContent) say('Menyambung...');
  });
  return tile;
}

function visible() {
  if (!state.mode || idle || document.hidden) return [];
  if (state.focus !== null) return state.cameras.filter((c) => c.id === state.focus);
  return pageItems(state.cameras, state.page, state.size);
}

function render() {
  state.page = clampPage(state.page, state.cameras.length, state.size);
  const onPage = pageItems(state.cameras, state.page, state.size);
  if (state.mode && !onPage.some((c) => c.id === state.selected)) state.selected = onPage[0]?.id ?? null;

  const list = visible();
  const wanted = new Map(list.map((c) => [c.id, tileKey(c)]));
  const now = Date.now();
  const keepWarm = !!state.mode && !idle && !document.hidden;
  const activeIDs = new Set(state.all.map((c) => c.id));

  // Tutup langsung bila keluar dari Pantau/Multikamera, idle, tab disembunyikan, atau kamera berubah/dihapus.
  // Saat hanya pindah tab filter (Semua/Gedung/Kelompok), simpan stream tetap hangat tanpa reconnect.
  for (const [id, tile] of tiles) {
    const cam = state.all.find((c) => c.id === id);
    const invalid = !keepWarm || !activeIDs.has(id) || (cam && tileKey(cam) !== tile.key);
    const inView = wanted.has(id);
    if (inView) tile.hiddenAt = 0;
    else if (!tile.hiddenAt) tile.hiddenAt = now;

    if (invalid || (!inView && now - tile.hiddenAt > POOL_TTL)) {
      tile.stop();
      tile.el.remove();
      tiles.delete(id);
    }
  }
  // Batasi total stream hangat agar memori & upload tetap terkendali.
  if (tiles.size > POOL_MAX) {
    const cold = [...tiles.entries()]
      .filter(([id]) => !wanted.has(id))
      .sort((a, b) => a[1].hiddenAt - b[1].hiddenAt);
    for (const [id, tile] of cold) {
      if (tiles.size <= POOL_MAX) break;
      tile.stop();
      tile.el.remove();
      tiles.delete(id);
    }
  }

  const box = $('live-grid');
  const shape = state.focus !== null ? { cols: 1, rows: 1, big: false } : grid(state.size, portrait.matches);
  box.style.gridTemplateColumns = `repeat(${shape.cols}, minmax(0, 1fr))`;
  if (state.focus !== null) {
    box.style.gridTemplateRows = 'minmax(0, 1fr)';
    box.style.gap = '0px';
    box.style.padding = '0px';
    box.style.maxWidth = '';
    box.style.width = '100%';
    box.style.marginInline = '';
    box.style.alignContent = 'stretch';
    box.style.overflowY = '';
  } else {
    const gap = state.size <= 4 ? 16 : 14;
    const headH = state.size > 6 ? 32 : 38;
    const padX = 12; // 6 left + 6 right
    const padY = 20; // 8 top + 12 bottom
    box.style.gridTemplateRows = '';
    box.style.gridAutoRows = 'max-content';
    box.style.gap = `${gap}px`;
    box.style.padding = '8px 6px 12px'; // ruang aman agar border & ring fokus atas/bawah/samping tidak terpotong
    box.style.scrollPadding = '10px 6px 14px';
    box.style.alignContent = 'start';
    box.style.width = '100%';
    box.style.overflowY = 'auto';

    // Di desktop landscape, sesuaikan lebar grid agar seluruh baris (mis. 4x3 atau 4x4)
    // pas 1 halaman penuh dengan rasio 16:9 tanpa scroll vertikal; grid 12 tampil lebih besar dari 16.
    const stage = $('live-stage');
    if (!portrait.matches && !shape.big && stage.clientHeight > 220 && stage.clientWidth > 480) {
      const availH = stage.clientHeight - padY - gap * (shape.rows - 1);
      const maxVideoH = Math.max(84, availH / shape.rows - headH);
      const maxTileW = maxVideoH * (16 / 9);
      const fitW = Math.floor(maxTileW * shape.cols + gap * (shape.cols - 1) + padX);
      if (fitW > 0 && fitW < stage.clientWidth) {
        box.style.maxWidth = `${fitW}px`;
        box.style.marginInline = 'auto';
      } else {
        box.style.maxWidth = '';
        box.style.marginInline = '';
      }
    } else {
      box.style.maxWidth = '';
      box.style.marginInline = '';
    }
  }
  box.toggleAttribute('data-compact', state.focus === null && state.size > 6);

  // Sembunyikan tile yang sedang tidak di tab aktif tanpa memindahkan node <video> di DOM.
  for (const [id, tile] of tiles) {
    if (!wanted.has(id)) {
      tile.el.hidden = true;
      tile.video.muted = true;
      tile.el.style.gridColumn = '';
      tile.el.style.gridRow = '';
      tile.el.style.order = '';
      tile.el.removeAttribute('data-selected');
    }
  }

  list.forEach((camera, i) => {
    let tile = tiles.get(camera.id);
    if (!tile) {
      tile = createTile(camera);
      tile.hiddenAt = 0;
      tiles.set(camera.id, tile);
      box.append(tile.el);
    }
    tile.el.hidden = false;
    tile.el.style.order = String(i);
    tile.video.muted = state.focus !== camera.id;
    const healthy = !!(camera.recording || camera.live || camera.direct_live);
    tile.status.classList.toggle('bg-good', healthy);
    tile.status.classList.toggle('bg-bad', !healthy);
    tile.el.toggleAttribute('data-selected', camera.id === state.selected);
    tile.el.style.gridColumn = tile.el.style.gridRow = shape.big && i === 0 ? 'span 2' : 'auto';
    // Kunci rasio video ke 16:9 di mode grid agar tidak gepeng atau berbingkai hitam.
    tile.screen.style.aspectRatio = state.focus === null && !(shape.big && i === 0) ? '16 / 9' : '';
    if (state.held === camera.id) {
      tile.video.dataset.held = '1';
      tile.video.pause();
    } else {
      delete tile.video.dataset.held;
      if (tile.video.paused) tile.video.play().catch(() => {});
    }
  });
  box.hidden = !state.cameras.length || idle;
  $('live-idle').hidden = !idle;
  $('live-idle-text').textContent = `Live dihentikan: ${idleAfter} menit tanpa aktivitas.`;
  $('live-empty').hidden = !!state.cameras.length;

  const pages = pageCount(state.cameras.length, state.size);
  $('live-page').textContent = `${state.page + 1} / ${pages}`;
  $('live-prev').disabled = state.focus !== null || state.page === 0;
  $('live-next').disabled = state.focus !== null || state.page >= pages - 1;
  $('live-back').hidden = state.focus === null;
  for (const b of $('live-sizes').children) b.setAttribute('aria-pressed', String(Number(b.textContent) === state.size));
  for (const chip of $('live-scopes').children) chip.setAttribute('aria-pressed', String(chip.dataset.scope === state.scope));
  showMessage();
  renderDock();
}

// ---- panel kamera terpilih ----

let shown = null; // kamera dan jendela yang garis waktunya sedang tampil
let request = 0;

function renderDock() {
  const camera = selectedCamera();
  if (state.mode) markSelected(camera?.id ?? null);
  $('live-selected').textContent = camera ? `${camera.workspace.name} / ${camera.name}` : 'Tidak ada kamera';
  const pantau = state.mode === 'pantau' && !!camera;
  $('live-controls').hidden = !pantau;
  $('live-timeline-box').hidden = !pantau;
  $('live-clip').hidden = !camera?.can_download;
  const held = !!camera && state.held === camera.id;
  $('live-hold').setAttribute('aria-pressed', String(held));
  $('live-hold').setAttribute('aria-label', held ? 'Putar' : 'Jeda');
  $('live-hold-icon').setAttribute('d', held ? 'M7 4l13 8-13 8z' : 'M6 5h4v14H6zM14 5h4v14h-4z');
  if (pantau) loadTimeline(camera);
  else shown = null;
}

async function loadTimeline(camera, force = false) {
  const window = hourWindow(Date.now(), HOURS);
  const key = `${camera.id}:${window.from}`;
  $('live-now').hidden = false;
  $('live-now').style.left = `${Math.min(99.7, ((Date.now() - window.from) / (window.to - window.from)) * 100)}%`;
  if (key === shown?.key && !force) return;
  const first = key !== shown?.key;
  shown = { key, camera, ...window };
  if (first) {
    $('live-segments').replaceChildren();
    const format = new Intl.DateTimeFormat('id-ID', { timeZone: camera.workspace.timezone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
    $('live-hours').replaceChildren(...Array.from({ length: HOURS + 1 }, (_, i) => element('span', '', format.format(window.from + i * 3_600_000))));
  }
  const current = ++request;
  const query = new URLSearchParams({ from: new Date(window.from).toISOString(), to: new Date(window.to).toISOString() });
  const segments = await api(`/api/cameras/${camera.id}/recordings?${query}`).catch(() => null);
  if (current !== request || !segments) return;
  $('live-segments').replaceChildren(...layout(segments, window.from, window.to).map(({ leftPct, widthPct, uncertain }) => {
    const bar = element('div', `absolute inset-y-[5px] min-w-px ${uncertain ? 'bg-amber-500' : 'bg-accent'}`);
    bar.style.left = `${leftPct}%`;
    bar.style.width = `${widthPct}%`;
    return bar;
  }));
}

$('live-timeline').addEventListener('click', (e) => {
  if (!shown) return;
  const box = e.currentTarget.getBoundingClientRect();
  const at = shown.from + ((e.clientX - box.left) / box.width) * (shown.to - shown.from);
  openRecording(shown.camera, Math.min(at, Date.now()));
});
$('live-rewind').addEventListener('click', () => {
  const camera = selectedCamera();
  if (camera) openRecording(camera, Date.now() - 10 * 60_000);
});
$('live-hold').addEventListener('click', () => {
  state.held = state.held === state.selected ? null : state.selected;
  render();
});
$('live-clip').addEventListener('click', () => {
  const camera = selectedCamera();
  if (!camera) return;
  const zone = camera.workspace.timezone;
  // Dua menit ke belakang, tetapi tidak menyeberang ke kemarin.
  let at = Date.now() - 2 * 60_000;
  if (dateIn(zone, at) !== dateIn(zone, Date.now())) at = Date.now();
  openClip(camera, at, say);
});

function turn(step) {
  if (state.focus !== null) return;
  state.page = clampPage(state.page + step, state.cameras.length, state.size);
  say('');
  render();
}

let dblFullscreen = false;

function back() {
  state.focus = null;
  if (dblFullscreen && document.fullscreenElement) {
    dblFullscreen = false;
    document.exitFullscreen?.().catch?.(() => {});
  }
  render();
}

function setSize(size) {
  state.page = pageAfterResize(state.page, state.size, size);
  state.size = size;
  state.focus = null;
  localStorage.setItem(`${state.mode}.size`, size);
  render();
}

for (const size of SIZES) {
  const b = button(String(size), () => setSize(size), 'h-[30px] min-w-[34px] rounded-[7px] border-0 px-1 font-bold aria-pressed:bg-accent aria-pressed:text-white');
  b.setAttribute('aria-label', size === 6 ? '6 kamera, satu besar' : `${size} kamera`);
  $('live-sizes').append(b);
}
$('live-prev').addEventListener('click', () => turn(-1));
$('live-next').addEventListener('click', () => turn(1));
$('live-back').addEventListener('click', back);
$('live-full').addEventListener('click', () => $('live-stage').requestFullscreen?.());
$('live-grid').addEventListener('dblclick', (e) => {
  if (e.target.closest('button')) return;
  if (document.fullscreenElement) {
    document.exitFullscreen?.().catch?.(() => {});
    return;
  }
  const tileEl = e.target.closest('[data-camera-id]');
  if (!tileEl) return;
  const id = Number(tileEl.dataset.cameraId);
  if (!Number.isFinite(id)) return;
  state.focus = id;
  state.selected = id;
  state.held = null;
  dblFullscreen = true;
  render();
  $('live-stage').requestFullscreen?.()?.catch?.(() => {});
});
document.addEventListener('fullscreenchange', () => {
  if (!document.fullscreenElement && dblFullscreen) {
    dblFullscreen = false;
    if (state.focus !== null) back();
  }
});
portrait.addEventListener('change', render);
if (typeof ResizeObserver !== 'undefined') {
  let resizeTimer;
  new ResizeObserver(() => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => { if (state.mode && state.focus === null) render(); }, 100);
  }).observe($('live-stage'));
}

function moveSelection(key) {
  const total = state.cameras.length;
  if (!total) return;

  // Mode 1 kamera penuh: panah langsung pindah ke kamera sebelumnya/berikutnya.
  if (state.focus !== null) {
    const idx = state.cameras.findIndex((c) => c.id === state.focus);
    if (idx === -1) return;
    const step = (key === 'ArrowRight' || key === 'ArrowDown') ? 1 : -1;
    const next = (idx + step + total) % total;
    const cam = state.cameras[next];
    state.focus = cam.id;
    state.selected = cam.id;
    state.held = null;
    state.page = Math.floor(next / state.size);
    render();
    return;
  }

  const shape = grid(state.size, portrait.matches);
  const cols = shape.cols;
  const onPage = pageItems(state.cameras, state.page, state.size);
  if (!onPage.length) return;
  const cur = Math.max(0, onPage.findIndex((c) => c.id === state.selected));
  const pages = Math.max(1, Math.ceil(total / state.size));
  let target = cur;

  if (key === 'ArrowRight') {
    if (cur + 1 < onPage.length) target = cur + 1;
    else if (state.page + 1 < pages) {
      state.page += 1;
      state.selected = pageItems(state.cameras, state.page, state.size)[0]?.id ?? null;
      state.held = null;
      render();
      scrollSelectedTile();
      return;
    }
  } else if (key === 'ArrowLeft') {
    if (cur - 1 >= 0) target = cur - 1;
    else if (state.page > 0) {
      state.page -= 1;
      const prevPage = pageItems(state.cameras, state.page, state.size);
      state.selected = prevPage[prevPage.length - 1]?.id ?? null;
      state.held = null;
      render();
      scrollSelectedTile();
      return;
    }
  } else if (key === 'ArrowDown') {
    if (cur + cols < onPage.length) target = cur + cols;
    else if (Math.floor(cur / cols) < Math.floor((onPage.length - 1) / cols)) target = onPage.length - 1;
    else if (state.page + 1 < pages) {
      state.page += 1;
      const nextPage = pageItems(state.cameras, state.page, state.size);
      target = Math.min(cur % cols, nextPage.length - 1);
      state.selected = nextPage[target]?.id ?? null;
      state.held = null;
      render();
      scrollSelectedTile();
      return;
    }
  } else if (key === 'ArrowUp') {
    if (cur - cols >= 0) target = cur - cols;
    else if (state.page > 0) {
      state.page -= 1;
      const prevPage = pageItems(state.cameras, state.page, state.size);
      const col = cur % cols;
      const lastRowStart = Math.floor((prevPage.length - 1) / cols) * cols;
      target = Math.min(lastRowStart + col, prevPage.length - 1);
      state.selected = prevPage[target]?.id ?? null;
      state.held = null;
      render();
      scrollSelectedTile();
      return;
    }
  }

  const nextCam = onPage[target];
  if (nextCam && nextCam.id !== state.selected) {
    state.selected = nextCam.id;
    state.held = null;
    say('');
    render();
    scrollSelectedTile();
  }
}

function scrollSelectedTile() {
  const tile = tiles.get(state.selected);
  tile?.el?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
}

document.addEventListener('keydown', (e) => {
  if (!state.mode || e.target.closest('input, select, textarea, dialog')) return;
  if (e.key === 'ArrowLeft' || e.key === 'ArrowRight' || e.key === 'ArrowUp' || e.key === 'ArrowDown') {
    e.preventDefault();
    moveSelection(e.key);
  } else if (e.key === 'Enter' && state.focus === null && state.selected !== null && !e.target.closest('button, a')) {
    e.preventDefault();
    toggleFocus(state.selected);
  } else if (e.key === 'Escape') {
    back();
  }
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
  if (state.mode && !idle && isIdle(touched, Date.now(), idleAfter)) {
    idle = true;
    render();
  }
  for (const tile of tiles.values()) {
    tile.clock.textContent = new Intl.DateTimeFormat('id-ID', { timeZone: tile.zone, timeStyle: 'medium' }).format(Date.now());
  }
}, 1000);

// Potongan baru terus terunggah selagi halaman dibiarkan terbuka.
setInterval(() => {
  if (state.mode === 'pantau' && shown && !document.hidden) loadTimeline(shown.camera, true);
}, 30_000);
