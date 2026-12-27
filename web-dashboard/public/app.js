import { dayRange, layout, segmentAt, nextSegment } from './timeline.js';
import { CLIP_LENGTHS, wallTime, timeOfDay, clipURL, clipName, clipNotice, clipFailure } from './clip.js';
import { $, api, element, formDialog, statusBadge, handleUnauthorized, Unauthorized } from './ui.js';
import { loadManage } from './manage.js';
import { loadDevices } from './devices.js';
import { setCameras, showLive, focusCamera } from './live.js';

const video = $('video');
const SPEEDS = [1, 1.5, 2, 4];

const state = {
  me: null,
  camera: null, // {id, name, can_download, workspace}
  day: null, // {from, to} dalam ms
  segments: [],
  index: -1,
  speed: 1,
  request: 0, // untuk mengabaikan balasan lama
};

// ---- masuk dan keluar ----

function showLogin() {
  showLive(false);
  video.pause();
  video.removeAttribute('src');
  video.load();
  $('app').hidden = true;
  $('login').hidden = false;
  for (const dialog of document.querySelectorAll('dialog')) dialog.close();
}
handleUnauthorized(showLogin);

$('login-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const form = e.target;
  const error = $('login-error');
  error.hidden = true;
  let res;
  try {
    res = await fetch('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: form.email.value, password: form.password.value }),
    });
  } catch {
    res = null;
  }
  if (res?.ok) {
    form.reset();
    start();
    return;
  }
  error.textContent =
    res?.status === 401 ? 'Email atau kata sandi salah.'
    : res?.status === 429 ? 'Terlalu banyak percobaan. Coba lagi 15 menit lagi.'
    : 'Server tidak bisa dihubungi. Coba lagi.';
  error.hidden = false;
});

$('logout').addEventListener('click', async () => {
  await fetch('/api/auth/logout', { method: 'POST' }).catch(() => {});
  location.reload();
});

async function start() {
  try {
    state.me = await api('/api/me');
    $('login').hidden = true;
    $('app').hidden = false;
    $('user').textContent = state.me.name;
    $('manage-link').hidden = !state.me.can_manage;
    await route();
  } catch (err) {
    if (!(err instanceof Unauthorized)) {
      showLogin();
      $('login-error').textContent = 'Server tidak bisa dihubungi. Coba lagi.';
      $('login-error').hidden = false;
    }
  }
}

// ---- halaman ----

const PAGES = ['pantau', 'rekaman', 'kelola', 'perangkat'];

async function route() {
  if (!state.me) return;
  let page = location.hash.slice(1);
  if (!PAGES.includes(page) || (page === 'kelola' && !state.me.can_manage)) page = 'pantau';
  const watching = page === 'pantau' || page === 'rekaman';
  for (const name of PAGES) $(`page-${name}`).hidden = name !== page;
  $('watch').hidden = !watching;
  for (const link of document.querySelectorAll('.page-link')) {
    if (link.hash === `#${page}`) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  }
  $('menu').hidden = !watching;
  if (page !== 'rekaman') video.pause();
  showLive(page === 'pantau');
  if (page === 'kelola') await loadManage(state.me);
  else if (page === 'perangkat') await loadDevices();
  else await loadTree(); // kamera dan izin bisa berubah sejak terakhir dibuka
}

window.addEventListener('hashchange', () => route().catch(() => {}));

// ---- daftar kamera ----

async function loadTree() {
  const tree = $('tree');
  const workspaces = await api('/api/workspaces');
  const lists = await Promise.all(workspaces.map((w) => api(`/api/workspaces/${w.id}/cameras`)));
  setCameras(workspaces.flatMap((workspace, i) => lists[i].map((cam) => ({ ...cam, workspace }))));
  tree.replaceChildren();
  workspaces.forEach((workspace, i) => {
    const group = element('details', 'mb-1');
    group.open = true;
    group.append(element('summary', 'cursor-pointer py-1 font-medium', workspace.name));
    for (const cam of lists[i]) {
      const button = element('button', 'camera flex w-full flex-wrap items-center justify-between gap-x-2 rounded px-3 py-1.5 text-left hover:bg-zinc-800 aria-current:bg-zinc-800 aria-current:text-accent');
      button.type = 'button';
      button.append(element('span', '', cam.name), statusBadge(cam, workspace.node));
      if (state.camera?.id === cam.id) button.setAttribute('aria-current', 'true');
      button.addEventListener('click', () => {
        if (!$('page-pantau').hidden) {
          closeTree();
          return focusCamera(cam.id);
        }
        selectCamera(button, { id: cam.id, name: cam.name, can_download: cam.can_download, workspace });
      });
      group.append(button);
    }
    tree.append(group);
  });
  if (!workspaces.length) tree.append(element('p', 'text-zinc-400', 'Belum ada kamera yang bisa Anda lihat.'));
}

$('menu').addEventListener('click', () => {
  const open = $('tree').classList.toggle('hidden') === false;
  $('menu').setAttribute('aria-expanded', String(open));
});

function closeTree() {
  $('tree').classList.add('hidden');
  $('menu').setAttribute('aria-expanded', 'false');
}

function selectCamera(button, camera) {
  for (const b of document.querySelectorAll('.camera')) b.removeAttribute('aria-current');
  button.setAttribute('aria-current', 'true');
  closeTree();
  state.camera = camera;
  $('title').textContent = `${camera.workspace.name} - ${camera.name}`;
  if (!$('date').value) $('date').value = today(camera.workspace.timezone);
  loadDay();
}

const today = (timeZone) => new Intl.DateTimeFormat('en-CA', { timeZone }).format(new Date());

$('date').addEventListener('change', () => state.camera && $('date').value && loadDay());
$('retry').addEventListener('click', () => loadDay());

// ---- rekaman satu hari ----

async function loadDay() {
  const request = ++state.request;
  const { from, to } = dayRange($('date').value, state.camera.workspace.timezone);
  stop();
  state.day = { from: +from, to: +to };
  state.segments = [];
  render();
  $('retry').hidden = true;
  $('status').textContent = 'Memuat rekaman...';
  try {
    const query = new URLSearchParams({ from: from.toISOString(), to: to.toISOString() });
    const segments = await api(`/api/cameras/${state.camera.id}/recordings?${query}`);
    if (request !== state.request) return;
    state.segments = segments;
    render();
    const unsure = segments.filter((s) => s.time_uncertain).length;
    $('status').textContent = segments.length ? `${segments.length} potongan rekaman.` : 'Tidak ada rekaman pada tanggal ini.';
    if (unsure) $('status').textContent += ` ${unsure} di antaranya (kuning) jamnya tidak pasti.`;
    // Potongan pertama bisa mulai sebelum tengah malam: tampilkan dari awal hari.
    if (segments.length) play(0, Math.max(0, (state.day.from - Date.parse(segments[0].started_at)) / 1000), false);
  } catch (err) {
    if (request !== state.request || err instanceof Unauthorized) return;
    $('status').textContent = 'Rekaman tidak bisa dimuat.';
    $('retry').hidden = false;
  }
}

function render() {
  const bars = layout(state.segments, state.day.from, state.day.to).map(({ leftPct, widthPct, uncertain }) => {
    const bar = element('div', `absolute inset-y-0 min-w-px ${uncertain ? 'bg-amber-500' : 'bg-sky-600'}`);
    bar.style.left = `${leftPct}%`;
    bar.style.width = `${widthPct}%`;
    return bar;
  });
  $('segments').replaceChildren(...bars);
}

// ---- pemutar ----

function stop() {
  state.index = -1;
  $('download').hidden = true;
  $('clip').hidden = true;
  video.pause();
  video.removeAttribute('src');
  video.load();
  $('cursor').hidden = true;
  $('clock').textContent = '';
  $('video-error').hidden = true;
}

function play(index, offsetSec, autoplay = true) {
  const segment = state.segments[index];
  if (!segment) return;
  $('video-error').hidden = true;
  const seek = () => {
    video.currentTime = offsetSec;
    video.playbackRate = state.speed;
    if (autoplay) video.play().catch(() => {});
  };
  if (state.index === index && video.readyState > 0) {
    seek();
    return;
  }
  state.index = index;
  $('download').hidden = !state.camera.can_download;
  $('clip').hidden = !state.camera.can_download;
  $('download').href = `/api/recordings/${segment.id}/download`;
  video.src = `/api/recordings/${segment.id}/stream`;
  video.onloadedmetadata = seek; // satu penanda saja: pilihan terakhir yang berlaku
  showPosition();
}

function seekTo(ms) {
  const hit = segmentAt(state.segments, ms);
  if (hit) return play(hit.index, hit.offsetSec);
  const next = nextSegment(state.segments, ms);
  if (next !== null) play(next, 0);
}

function position() {
  if (state.index < 0) return state.day?.from ?? 0;
  return Date.parse(state.segments[state.index].started_at) + video.currentTime * 1000;
}

function showPosition() {
  if (state.index < 0) return;
  const at = position();
  const zone = state.camera.workspace.timezone;
  const clock = new Intl.DateTimeFormat('id-ID', { timeZone: zone, dateStyle: 'medium', timeStyle: 'medium' }).format(at);
  $('clock').textContent = clock;
  const fraction = Math.min(1, Math.max(0, (at - state.day.from) / (state.day.to - state.day.from)));
  $('cursor').hidden = false;
  $('cursor').style.left = `${fraction * 100}%`;
  $('timeline').setAttribute('aria-valuenow', String(Math.round(fraction * 86400)));
  $('timeline').setAttribute('aria-valuetext', clock);
}

// ---- klip kejadian ----

$('clip').addEventListener('click', () => {
  const { id, workspace } = state.camera;
  const date = $('date').value;
  const zone = workspace.timezone;
  // Potongan pertama bisa mulai sebelum tengah malam: kolom jam tetap di tanggal ini.
  const at = Math.max(position(), state.day.from);
  video.pause();
  formDialog('Unduh klip', [
    { name: 'time', label: 'Mulai jam', type: 'time', step: 1, value: timeOfDay(at, zone), required: true },
    { name: 'length', label: 'Lama', options: CLIP_LENGTHS, value: '60', hint: 'Klip bisa mulai beberapa detik lebih awal dari jam yang dipilih.' },
  ], ({ time, length }) => saveClip(clipURL(id, wallTime(date, time, zone), length)), { action: 'Unduh' });
});

async function saveClip(url) {
  const res = await fetch(url, { credentials: 'same-origin' }).catch(() => null);
  if (res?.status === 401) {
    showLogin();
    throw new Unauthorized();
  }
  if (!res?.ok) throw new Error(clipFailure((await res?.json().catch(() => null))?.error));
  const link = element('a', '');
  link.href = URL.createObjectURL(await res.blob());
  link.download = clipName(res.headers.get('Content-Disposition'));
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
  const notice = clipNotice(res.headers.get('X-Clip-Gap-Seconds'));
  if (notice) $('status').textContent = notice;
}

video.addEventListener('timeupdate', showPosition);
video.addEventListener('play', () => { $('play').textContent = 'Jeda'; video.playbackRate = state.speed; });
video.addEventListener('pause', () => { $('play').textContent = 'Putar'; });
video.addEventListener('ended', () => play(state.index + 1, 0));

video.addEventListener('error', async () => {
  const code = video.error?.code;
  if (state.index < 0 || !code) return;
  const url = `/api/recordings/${state.segments[state.index].id}/stream`;
  // Bedakan codec yang tidak didukung dari file yang gagal diambil.
  const res = await fetch(url, { headers: { Range: 'bytes=0-0' } }).catch(() => null);
  if (res?.status === 401) return showLogin();
  $('video-error').textContent =
    res?.ok && (code === 3 || code === 4)
      ? 'Browser ini tidak bisa memutar video kamera ini (H.265). Coba Chrome atau Safari versi baru.'
      : 'Rekaman tidak bisa dimuat.';
  $('video-error').hidden = false;
});

$('play').addEventListener('click', () => (video.paused ? video.play().catch(() => {}) : video.pause()));
$('prev').addEventListener('click', () => state.index > 0 && play(state.index - 1, 0));
$('next').addEventListener('click', () => state.index >= 0 && play(state.index + 1, 0));

for (const speed of SPEEDS) {
  const button = element('button', 'rounded border border-zinc-700 px-2 py-1 aria-pressed:bg-accent aria-pressed:text-night', `${String(speed).replace('.', ',')}x`);
  button.type = 'button';
  button.setAttribute('aria-pressed', String(speed === 1));
  button.addEventListener('click', () => {
    state.speed = speed;
    video.playbackRate = speed;
    for (const b of $('speeds').children) b.setAttribute('aria-pressed', String(b === button));
  });
  $('speeds').append(button);
}

$('timeline').addEventListener('click', (e) => {
  if (!state.day) return;
  const box = e.currentTarget.getBoundingClientRect();
  const fraction = (e.clientX - box.left) / box.width;
  seekTo(state.day.from + fraction * (state.day.to - state.day.from));
});

$('timeline').addEventListener('keydown', (e) => {
  const direction = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
  if (!direction || state.index < 0) return;
  e.preventDefault();
  const target = position() + direction * (e.shiftKey ? 60 : 10) * 1000;
  const hit = segmentAt(state.segments, target);
  if (hit) return play(hit.index, hit.offsetSec);
  // Di bagian kosong: loncat ke potongan sebelah, sesuai arah.
  const next = nextSegment(state.segments, target);
  if (direction > 0) {
    if (next !== null) play(next, 0);
  } else {
    const previous = (next ?? state.segments.length) - 1;
    if (previous >= 0) play(previous, Math.max(0, state.segments[previous].duration_ms / 1000 - 10));
  }
});

// Status dan izin kamera bisa berubah selagi Pantau dibiarkan terbuka.
setInterval(() => {
  if (state.me && !$('app').hidden && !$('page-pantau').hidden && !document.hidden) loadTree().catch(() => {});
}, 30000);

start();
