import { dayRange, layout, segmentAt, nextSegment, gaps, gapText } from './timeline.js';
import { renderCalendar } from './calendar.js';
import { $, api, element, button, handleUnauthorized, Unauthorized } from './ui.js';
import { openClip, dateIn } from './clipdialog.js';
import { renderTree, markSelected, handlePick } from './sidebar.js';
import { loadManage, leaveManage } from './manage.js';
import { loadDevices } from './devices.js';
import { setCameras, showLive, focusCamera, openSingleCamera, selectedCamera, handleOpenRecording, getIdleMinutes, setIdleMinutes, handleLiveBack } from './live.js';
import { isMobile, onMobileChange, configureMobile, setMobileData, renderMobileAkun, setMobileWatchHeader } from './mobile.js';

const video = $('video');
const SPEEDS = [1, 1.5, 2, 4];
let mobileLiveCam = null; // kamera tunggal yang sedang dibuka dari beranda HP

const state = {
  me: null,
  camera: null, // {id, name, can_download, workspace}
  day: null, // {from, to} dalam ms
  segments: [],
  index: -1,
  speed: 1,
  request: 0, // untuk mengabaikan balasan lama
  pending: null, // saat yang diminta dari halaman Pantau, menunggu rekaman termuat
  days: null, // Set tanggal berrekaman kamera terpilih; null selama belum dimuat
  retention: 0,
  month: '', // bulan yang tampil di kalender
};

// ---- masuk dan keluar ----

function showLogin() {
  mobileLiveCam = null;
  showLive(null);
  video.pause();
  video.removeAttribute('src');
  video.load();
  $('app').hidden = true;
  $('mobile-home').hidden = true;
  $('login').hidden = false;
  $('login-form').hidden = false;
  $('password-form').hidden = true;
  $('login-notice').hidden = true;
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

$('peek').addEventListener('click', () => {
  const input = $('login-form').elements.namedItem('password');
  const show = input.type === 'password';
  input.type = show ? 'text' : 'password';
  $('peek').textContent = show ? 'Tutup' : 'Lihat';
  $('peek').setAttribute('aria-pressed', String(show));
});

// Menu akun tertutup bila diklik di luarnya.
document.addEventListener('click', (e) => {
  if (!$('account').contains(e.target)) $('account').open = false;
});

const todayFormat = new Intl.DateTimeFormat('id-ID', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
const nowFormat = new Intl.DateTimeFormat('id-ID', { timeStyle: 'medium' });
function tick() {
  $('today').textContent = todayFormat.format(Date.now());
  $('now').textContent = nowFormat.format(Date.now());
}
setInterval(tick, 1000);
tick();

async function doLogout() {
  await fetch('/api/auth/logout', { method: 'POST' }).catch(() => {});
  location.reload();
}
$('logout').addEventListener('click', doLogout);
$('ma-logout').addEventListener('click', doLogout);

// ---- link buat kata sandi (#sandi=...) ----

let linkToken = '';

function takePasswordLink() {
  if (!location.hash.startsWith('#sandi=')) return false;
  linkToken = location.hash.slice('#sandi='.length);
  history.replaceState(null, '', location.pathname); // token tidak tertinggal di riwayat peramban
  showLogin();
  $('login-form').hidden = true;
  $('password-form').hidden = false;
  $('password-error').hidden = true;
  return true;
}

$('password-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const form = e.target;
  const error = $('password-error');
  const password = form.elements.namedItem('password').value;
  error.hidden = true;
  if (password !== form.elements.namedItem('again').value) {
    error.textContent = 'Kata sandi tidak sama.';
    error.hidden = false;
    return;
  }
  let res;
  try {
    res = await fetch('/api/auth/password-link', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token: linkToken, password }),
    });
  } catch {
    res = null;
  }
  if (res?.ok) {
    form.reset();
    showLogin();
    $('login-notice').textContent = 'Kata sandi tersimpan. Silakan masuk.';
    $('login-notice').hidden = false;
    return;
  }
  error.textContent =
    res?.status === 404 ? 'Link sudah dipakai atau kedaluwarsa. Minta link baru ke admin.'
    : res?.status === 400 ? 'Kata sandi harus 12 sampai 72 karakter.'
    : 'Server tidak bisa dihubungi. Coba lagi.';
  error.hidden = false;
});

async function start() {
  try {
    state.me = await api('/api/me');
    $('login').hidden = true;
    $('app').hidden = false;
    $('user').textContent = state.me.name;
    $('avatar').textContent = state.me.name.slice(0, 1);
    $('account-email').textContent = state.me.email;
    $('account').querySelector('summary').setAttribute('aria-label', `Akun ${state.me.name}`);
    $('manage-link').hidden = $('mobile-manage-link').hidden = !state.me.can_manage;
    $('users-link').hidden = $('groups-link').hidden = $('system-link').hidden = !state.me.is_super_admin;
    $('storage-off').hidden = !state.me.storage_off;
    renderMobileAkun(state.me, getIdleMinutes());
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

const WATCH = ['pantau', 'multi', 'rekaman'];
const MANAGE = ['kelola', 'kelompok', 'bagikan', 'akun', 'server'];
const ROOT_ONLY = ['kelompok', 'akun', 'server'];

function currentPage() {
  const page = location.hash.slice(1);
  if (ROOT_ONLY.includes(page) && !state.me.is_super_admin) return state.me.can_manage ? 'kelola' : 'pantau';
  if (MANAGE.includes(page)) return state.me.can_manage ? page : 'pantau';
  return WATCH.includes(page) || page === 'perangkat' ? page : 'pantau';
}

async function route() {
  if (!state.me) return;
  const page = currentPage();
  const mobile = isMobile();
  if (page !== 'pantau') mobileLiveCam = null;
  const showHome = page === 'pantau' && !mobileLiveCam;
  const watchingSingle = page === 'pantau' && !!mobileLiveCam;
  const watching = WATCH.includes(page) && !showHome;

  $('mobile-home').hidden = !showHome;
  $('watch').hidden = !watching;
  $('manage').hidden = WATCH.includes(page);
  $('page-pantau').hidden = (page !== 'pantau' && page !== 'multi') || showHome;
  $('page-rekaman').hidden = page !== 'rekaman';
  $('page-perangkat').hidden = page !== 'perangkat';
  $('manage-body').hidden = page === 'perangkat';
  $('manage-menu').hidden = !state.me.can_manage || (mobile && page === 'perangkat');
  $('sidebar').hidden = page === 'multi';
  $('menu').hidden = !watching || page === 'multi';
  $('mobile-nav').hidden = watchingSingle || page === 'multi';
  closeTree();

  if (page === 'multi' && mobile) setMobileWatchHeader('Multi layar', 'Ketuk kamera untuk membuka');
  else if (watchingSingle && mobile) setMobileWatchHeader(mobileLiveCam.name, mobileLiveCam.workspace.name);

  for (const link of document.querySelectorAll('.page-link')) {
    const nav = link.dataset.nav;
    const current = nav === 'kamera' ? (page === 'pantau' || page === 'multi')
      : nav === 'rekaman' ? page === 'rekaman'
      : nav === 'kelola' ? MANAGE.includes(page)
      : nav === 'akun' ? page === 'perangkat'
      : link.hash === `#${page}` || (link.id === 'manage-link' && MANAGE.includes(page));
    if (current) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  }
  if (page !== 'rekaman') video.pause();
  if (showHome) showLive(null);
  else showLive(page === 'pantau' || page === 'multi' ? page : null);

  if (MANAGE.includes(page)) return loadManage(state.me, page);
  leaveManage();
  if (page === 'perangkat') {
    renderMobileAkun(state.me, getIdleMinutes());
    return loadDevices();
  }
  await loadTree(); // kamera dan izin bisa berubah sejak terakhir dibuka
  if (watchingSingle) openSingleCamera(mobileLiveCam.id);
  if (page === 'rekaman') openRecordingPage();
}

window.addEventListener('hashchange', () => {
  mobileLiveCam = null;
  if (!takePasswordLink()) route().catch(() => {});
});
onMobileChange(() => {
  if (!state.me) return;
  route().catch(() => {});
});
handleLiveBack(() => {
  if (currentPage() !== 'pantau' || !mobileLiveCam) return false;
  mobileLiveCam = null;
  route().catch(() => {});
  return true;
});
for (const link of document.querySelectorAll('a[href="#pantau"]')) {
  link.addEventListener('click', () => {
    if (currentPage() === 'pantau' && mobileLiveCam) {
      mobileLiveCam = null;
      route().catch(() => {});
    }
  });
}

// ---- daftar kamera ----

async function loadTree() {
  const [workspaces, groups] = await Promise.all([api('/api/workspaces'), api('/api/groups')]);
  const lists = await Promise.all(workspaces.map((w) => api(`/api/workspaces/${w.id}/cameras`)));
  const cameras = workspaces.flatMap((workspace, i) => lists[i].map((cam) => ({ ...cam, workspace })));
  setCameras(cameras, groups);
  setMobileData(cameras, groups);
  renderTree(workspaces, lists);
  refreshChosen(cameras);
  if (!$('page-rekaman').hidden) markSelected(state.camera?.id ?? null);
}

$('menu').addEventListener('click', () => {
  const open = $('sidebar').toggleAttribute('data-open');
  $('menu').setAttribute('aria-expanded', String(open));
});
$('mr-camera-btn').addEventListener('click', () => {
  const open = $('sidebar').toggleAttribute('data-open');
  $('mr-camera-btn').setAttribute('aria-expanded', String(open));
});
$('mw-back').addEventListener('click', () => {
  mobileLiveCam = null;
  if (currentPage() === 'multi') location.hash = '#pantau';
  else route().catch(() => {});
});

configureMobile({
  onOpenLive(cam) {
    mobileLiveCam = cam;
    route().catch(() => {});
  },
  onOpenRecordings(cam) {
    if (cam) {
      state.pending = null;
      chooseCamera(cam, cam.workspace);
    }
    location.hash = '#rekaman';
  },
  onOpenMulti() {
    mobileLiveCam = null;
    location.hash = '#multi';
  },
  onOpenClip() {
    location.hash = '#rekaman';
    setTimeout(() => {
      if ($('status')) $('status').textContent = 'Pilih jam di garis waktu, lalu tekan Unduh klip.';
    }, 50);
  },
  onIdleChange(minutes) {
    setIdleMinutes(minutes);
  },
});

setInterval(() => {
  if (state.me && !$('mobile-home').hidden && !document.hidden) loadTree().catch(() => {});
}, 30_000);

function closeTree() {
  $('sidebar').removeAttribute('data-open');
  $('menu').setAttribute('aria-expanded', 'false');
  $('mr-camera-btn').setAttribute('aria-expanded', 'false');
}

handlePick((camera, workspace) => {
  closeTree();
  if (!$('page-pantau').hidden) return focusCamera(camera.id);
  state.pending = null;
  chooseCamera(camera, workspace);
  markSelected(camera.id);
  loadDay();
});

function chooseCamera(camera, workspace) {
  if (state.camera?.id !== camera.id) state.days = null;
  state.camera = { id: camera.id, name: camera.name, can_download: camera.can_download, workspace };
  $('title').textContent = `${workspace.name} / ${camera.name}`;
  if (!$('date').value) $('date').value = dateIn(workspace.timezone, Date.now());
}

// Kamera yang sedang dibuka di Rekaman bisa dicabut izinnya, dinonaktifkan,
// atau pilihan akun sebelumnya: rekamannya tidak boleh tetap tampil.
function refreshChosen(cameras) {
  if (!state.camera) return;
  const camera = cameras.find((c) => c.id === state.camera.id);
  if (camera) {
    state.camera.can_download = camera.can_download;
    $('download').hidden = $('clip').hidden = state.index < 0 || !camera.can_download;
    return;
  }
  state.request++; // balasan yang masih ditunggu tidak berlaku lagi
  stop();
  state.camera = null;
  state.day = null;
  state.segments = [];
  state.pending = null;
  $('segments').replaceChildren();
  $('calendar').hidden = true;
  $('gaps').textContent = '';
  $('title').textContent = 'Pilih kamera';
  $('status').textContent = '';
  $('retry').hidden = true;
}

// Halaman Rekaman memakai kamera yang terpilih di Pantau bila belum ada pilihan.
function openRecordingPage() {
  if (!state.camera) {
    const camera = selectedCamera();
    if (!camera) return;
    chooseCamera(camera, camera.workspace);
    markSelected(camera.id);
    loadDay();
  } else if (state.pending !== null) {
    loadDay();
  }
}

handleOpenRecording((camera, ms) => {
  state.pending = ms;
  chooseCamera(camera, camera.workspace);
  $('date').value = dateIn(camera.workspace.timezone, ms);
  location.hash = '#rekaman';
});

$('retry').addEventListener('click', () => loadDay());

// ---- kalender ----

function drawCalendar() {
  if (!state.camera) return;
  $('calendar').hidden = false;
  renderCalendar($('calendar'), {
    month: state.month,
    selected: $('date').value,
    days: state.days,
    today: dateIn(state.camera.workspace.timezone, Date.now()),
    retention: state.retention,
    onPick(date) {
      $('date').value = date;
      state.pending = null;
      loadDay();
    },
    onMonth(month) {
      state.month = month;
      drawCalendar();
    },
  });
}

// Dimuat ulang tiap ganti hari: hari ini bisa baru saja punya rekaman.
async function loadDays(camera) {
  try {
    const { days, retention_days: retention } = await api(`/api/cameras/${camera}/recording-days`);
    if (state.camera?.id !== camera) return;
    state.days = new Set(days);
    state.retention = retention;
    drawCalendar();
  } catch {
    // Kalender tetap bisa dipakai tanpa tanda; galat masuk ditangani api().
  }
}

// ---- rekaman satu hari ----

async function loadDay() {
  const request = ++state.request;
  const { from, to } = dayRange($('date').value, state.camera.workspace.timezone);
  stop();
  state.day = { from: +from, to: +to };
  state.segments = [];
  render();
  state.month = $('date').value.slice(0, 7);
  drawCalendar();
  loadDays(state.camera.id);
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
    const wanted = state.pending;
    state.pending = null;
    if (!segments.length) return;
    if (wanted !== null && seekTo(wanted)) return;
    if (wanted !== null) {
      $('status').textContent = 'Belum ada rekaman pada jam itu. Yang baru saja terjadi mungkin belum terunggah.';
      return play(segments.length - 1, 0, false);
    }
    // Potongan pertama bisa mulai sebelum tengah malam: tampilkan dari awal hari.
    play(0, Math.max(0, (state.day.from - Date.parse(segments[0].started_at)) / 1000), false);
  } catch (err) {
    if (request !== state.request || err instanceof Unauthorized) return;
    $('status').textContent = 'Rekaman tidak bisa dimuat.';
    $('retry').hidden = false;
  }
}

function render() {
  const bars = layout(state.segments, state.day.from, state.day.to).map(({ leftPct, widthPct, uncertain }) => {
    const bar = element('div', `absolute inset-y-0 min-w-px ${uncertain ? 'bg-amber-500' : 'bg-accent'}`);
    bar.classList.add('inset-y-[5px]');
    bar.classList.remove('inset-y-0');
    bar.style.left = `${leftPct}%`;
    bar.style.width = `${widthPct}%`;
    return bar;
  });
  const { from, to } = state.day;
  const holes = gaps(state.segments, from, to, Date.now());
  const red = holes.map((hole) => {
    const bar = element('div', 'absolute inset-y-[5px] bg-[#7a3530]');
    bar.style.left = `${((hole.from - from) / (to - from)) * 100}%`;
    bar.style.width = `${((hole.to - hole.from) / (to - from)) * 100}%`;
    return bar;
  });
  $('segments').replaceChildren(...red, ...bars);
  $('gaps').textContent = gapText(holes, state.camera.workspace.timezone, to);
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

// Memutar dari saat itu, atau potongan sesudahnya. false bila tidak ada keduanya.
function seekTo(ms) {
  const hit = segmentAt(state.segments, ms);
  const next = hit ? null : nextSegment(state.segments, ms);
  if (hit) play(hit.index, hit.offsetSec);
  else if (next !== null) play(next, 0);
  return !!hit || next !== null;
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
  // Potongan pertama bisa mulai sebelum tengah malam: kolom jam tetap di tanggal ini.
  const at = Math.max(position(), state.day.from);
  video.pause();
  openClip(state.camera, at, (notice) => { $('status').textContent = notice; });
});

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
  const b = button(`${String(speed).replace('.', ',')}x`, () => {
    state.speed = speed;
    video.playbackRate = speed;
    for (const other of $('speeds').children) other.setAttribute('aria-pressed', String(other === b));
  }, 'h-[30px] rounded-[7px] border-0 px-2 font-bold aria-pressed:bg-accent aria-pressed:text-white');
  b.setAttribute('aria-pressed', String(speed === 1));
  $('speeds').append(b);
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

// Status dan izin kamera bisa berubah selagi halaman tonton dibiarkan terbuka.
setInterval(() => {
  if (state.me && !$('app').hidden && !$('watch').hidden && !document.hidden) loadTree().catch(() => {});
}, 30000);

if (!takePasswordLink()) start();
