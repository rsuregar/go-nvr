// Halaman Kelola: gedung dan kamera, kelompok, bagikan akses, akun user.
import { $, api, element, button, dot, formDialog, showDialog, showSecret, Unauthorized } from './ui.js';
import { ezvizURLs, hikvisionURLs, slugifyCode, rtspHost, guessSubnet, cameraStatus, gigabytes } from './status.js';
import { deviceList } from './devices.js';
import { shareTargets, shareRows, roleText, grantScopes, userGroups } from './access.js';
import { suggestGroups, suggestBuildings } from './presets.js';

const SECTIONS = {
  kelola: { title: 'Gedung & kamera', add: '+ Gedung baru' },
  kelompok: { title: 'Kelompok kamera', add: '+ Kelompok baru' },
  bagikan: { title: 'Bagikan akses', add: '+ Beri akses' },
  akun: { title: 'Akun user', add: '+ Akun baru' },
  server: { title: 'Server & Jaringan', add: '' },
};

let me;
let section = 'kelola';
let building = null; // id gedung yang sedang dibuka
let target = null; // sasaran yang sedang dilihat di Bagikan akses
let data = { workspaces: [], cameras: [], groups: [], permissions: [], users: [], system: null };
let request = 0; // untuk mengabaikan muatan lama
let sysTimer;

// Muatan yang belum selesai tidak boleh menggambar di atas halaman lain (Perangkat memakai wadah yang sama).
export function leaveManage() {
  request++;
  clearInterval(sysTimer);
  sysTimer = null;
}

export async function loadManage(user, next) {
  me = user;
  if (next !== section) say('');
  section = next;
  clearInterval(sysTimer);
  sysTimer = null;
  const current = ++request;
  $('manage-error').textContent = '';
  $('manage-title').textContent = SECTIONS[section].title;
  $('manage-add').textContent = SECTIONS[section].add;
  $('manage-add').hidden = true;
  if (section === 'server') {
    try {
      const system = await api('/api/system/status');
      if (current !== request) return;
      data.system = system;
      render();
      sysTimer = setInterval(async () => {
        if (section !== 'server' || document.hidden) return;
        try {
          const fresh = await api('/api/system/status');
          if (section === 'server' && current === request) {
            data.system = fresh;
            render();
          }
        } catch {}
      }, 10_000);
    } catch (err) {
      report(err);
    }
    return;
  }
  try {
    const workspaces = (await api('/api/workspaces')).filter((w) => w.can_manage);
    const [cameras, groups, permissions, users] = await Promise.all([
      Promise.all(workspaces.map((w) => api(`/api/workspaces/${w.id}/cameras`))),
      me.is_super_admin ? api('/api/groups') : [],
      api('/api/permissions'),
      me.is_super_admin ? api('/api/users') : [],
    ]);
    if (current !== request) return;
    data = { ...data, workspaces, cameras, groups, permissions, users };
    render();
  } catch (err) {
    report(err);
  }
}

function render() {
  const draw = { kelola: drawBuildings, kelompok: drawGroups, bagikan: drawSharing, akun: drawUsers, server: drawSystem }[section];
  $('manage-body').replaceChildren(...draw());
  $('manage-add').hidden = section === 'server' || (section !== 'bagikan' && !me.is_super_admin) || (section === 'bagikan' && !data.workspaces.length);
}

$('manage-add').addEventListener('click', () => ({ kelola: addBuilding, kelompok: () => groupDialog(), bagikan: () => permissionDialog(), akun: addUser }[section]()));

function say(text) {
  $('manage-message').textContent = text;
}

function report(err) {
  if (!(err instanceof Unauthorized)) $('manage-error').textContent = err.message;
}

const reload = () => loadManage(me, section);

// save menjalankan perubahan lalu memuat ulang halaman.
async function save(path, method, body) {
  const result = await api(path, { method, body });
  say('Tersimpan');
  await reload();
  return result;
}

// act: tombol tanpa form, dengan konfirmasi bila diminta.
function act(label, run, question, className = '') {
  return button(label, async () => {
    if (question && !confirm(question)) return;
    say('');
    try {
      await run();
    } catch (err) {
      report(err);
    }
  }, className);
}

function chips(items, selected, onPick, name) {
  const group = element('div', 'flex flex-wrap gap-2');
  group.setAttribute('role', 'group');
  group.setAttribute('aria-label', name);
  for (const [value, text] of items) {
    const chip = element('button', 'chip h-[38px] px-4', text);
    chip.type = 'button';
    chip.setAttribute('aria-pressed', String(value === selected));
    chip.addEventListener('click', () => onPick(value));
    group.append(chip);
  }
  return group;
}

function table(headers, rows, minWidth) {
  const el = element('table', `table ${minWidth}`);
  const head = element('tr', '');
  head.append(...headers.map((h) => element('th', '', h)));
  const thead = element('thead', '');
  thead.append(head);
  const body = element('tbody', '');
  body.append(...rows);
  el.append(thead, body);
  const scroll = element('div', 'overflow-x-auto');
  scroll.append(el);
  return scroll;
}

function cell(className, ...content) {
  const td = element('td', className);
  td.append(...content);
  return td;
}

// ---- gedung dan kamera ----

function buildingFields(workspace) {
  return [
    { name: 'name', label: 'Nama gedung', value: workspace?.name, required: true },
    { name: 'timezone', label: 'Zona waktu', value: workspace?.timezone ?? 'Asia/Jakarta', required: true },
    { name: 'camera_subnet', label: 'Subnet kamera (boleh kosong)', value: workspace?.camera_subnet, hint: 'Terisi otomatis saat pindai kamera, contoh 192.168.30.0/24.' },
    { name: 'wireguard_ip', label: 'IP WireGuard STB (boleh kosong)', value: workspace?.wireguard_ip, hint: 'Hanya untuk server yang memakai WireGuard, contoh 10.10.0.11. Server netra tidak memerlukannya.' },
  ];
}

const keyHint = 'Isikan ke "edge_key" di pengaturan agen STB. Kunci tidak bisa dilihat lagi.';

function addBuilding(preset) {
  formDialog('Gedung baru', [
    { name: 'slug', label: 'Slug', value: preset?.slug, required: true, hint: 'Huruf kecil, angka, tanda hubung. Tidak bisa diubah.' },
    ...buildingFields(preset),
  ], async (values) => {
    const created = await api('/api/workspaces', { method: 'POST', body: values });
    building = created.id; // gedung baru langsung terpilih saat halaman dimuat ulang
    say('Tersimpan');
    await reload();
    showSecret('Kunci STB', created.edge_key, keyHint);
  });
}

function nodeCards(workspace) {
  const node = workspace.node;
  const cards = !node && workspace.wireguard_ip
    ? [
        ['Mode', 'Tanpa STB (WireGuard)', 'text-good'],
        ['Subnet kamera', workspace.camera_subnet || '-'],
        ['IP WireGuard', workspace.wireguard_ip],
      ]
    : [
        ['STB', node ? (node.online ? 'Hidup' : 'Mati') : 'Belum terhubung', node ? (node.online ? 'text-good' : 'text-bad') : 'text-muted'],
        ['Disk sisa', node?.disk_total ? `${gigabytes(node.disk_free)} dari ${gigabytes(node.disk_total)}` : '-'],
        ['Antrean unggah', node ? String(node.queue) : '-'],
        ['Subnet kamera', workspace.camera_subnet || '-'],
        ['IP WireGuard', workspace.wireguard_ip || '-'],
      ];
  const grid = element('div', 'grid grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-2.5');
  for (const [name, value, color = ''] of cards) {
    const card = element('div', 'rounded-[10px] bg-night px-3 py-2.5');
    card.append(element('div', 'text-xs text-muted', name), element('strong', `text-base ${color}`, value));
    grid.append(card);
  }
  return grid;
}

function nodeText(node, timeZone, workspace) {
  if (!node) {
    return workspace?.wireguard_ip
      ? 'Terhubung langsung lewat WireGuard; pindai kamera berjalan otomatis dari VPS.'
      : 'STB belum pernah terhubung.';
  }
  const seen = new Intl.DateTimeFormat('id-ID', { timeZone, dateStyle: 'medium', timeStyle: 'short' }).format(new Date(node.last_seen_at));
  const parts = [`Terakhir terlihat ${seen}`, `terbuang ${node.dropped}`, `rusak ${node.bad}`];
  if (node.local_ips?.length) parts.push(`IP lokal ${node.local_ips.join(', ')}`);
  return parts.join(' · ');
}

function buildingPresetPanel() {
  const presets = me.is_super_admin ? suggestBuildings(data.workspaces) : [];
  if (!presets.length) return [];
  const panel = element('section', 'panel flex flex-col gap-2.5 p-4');
  const list = element('div', 'flex flex-wrap gap-2');
  list.append(...presets.map((p) => button(p.name, () => addBuilding(p))));
  panel.append(element('h2', 'text-[17px] font-bold', 'Gedung siap pakai'),
    element('p', 'text-muted', 'Pilih satu, periksa isinya, lalu simpan. Kunci STB tampil satu kali: salin sebelum ditutup.'), list);
  return [panel];
}

function drawBuildings() {
  const { workspaces, cameras } = data;
  if (!workspaces.length) return [element('p', 'text-muted', 'Belum ada gedung.'), ...buildingPresetPanel()];
  if (!workspaces.some((w) => w.id === building)) building = workspaces[0].id;
  const i = workspaces.findIndex((w) => w.id === building);
  const workspace = workspaces[i];
  const url = `/api/workspaces/${workspace.id}`;

  const picker = chips(workspaces.map((w, n) => [w.id, `${w.name} · ${cameras[n].length}`]), building, (id) => {
    building = id;
    say('');
    render();
  }, 'Gedung');

  const info = element('section', 'panel flex flex-col gap-3 p-4');
  const head = element('div', 'flex flex-wrap items-center gap-2');
  const title = element('h2', 'mr-auto text-[17px] font-bold', `${workspace.name} `);
  title.append(element('span', 'font-medium text-muted', `(${workspace.slug})`));
  head.append(title);
  if (me.is_super_admin) {
    head.append(
      button('Ubah gedung', () => formDialog('Ubah gedung', buildingFields(workspace), (v) => save(url, 'PATCH', v))),
      act('Kunci STB baru', async () => {
        const { edge_key } = await api(`${url}/edge-key`, { method: 'POST', body: {} });
        showSecret('Kunci STB baru', edge_key, keyHint);
      }, `Kunci lama langsung mati dan STB ${workspace.name} berhenti terhubung sampai kuncinya diganti. Lanjut?`),
      act('Hapus', () => save(url, 'DELETE'), `Hapus gedung ${workspace.name}?`, 'btn-danger'),
    );
  }
  info.append(head, nodeCards(workspace), element('p', 'text-xs text-muted', nodeText(workspace.node, workspace.timezone, workspace)));

  const list = element('section', 'panel px-4 pt-1.5 pb-3.5');
  const listHead = element('div', 'flex flex-wrap items-center gap-2.5 py-2.5');
  listHead.append(element('h2', 'mr-auto text-base font-bold', `Kamera (${cameras[i].length})`));
  const scan = button('Pindai kamera', () => scanDialog(workspace, cameras[i]));
  const add = element('button', 'btn-primary', '+ Tambah kamera');
  add.type = 'button';
  add.addEventListener('click', () => cameraDialog(workspace));
  listHead.append(scan, add);
  const rows = cameras[i].map((camera) => cameraRow(workspace, camera));
  list.append(listHead, rows.length ? table(['Nama', 'Kode', 'Keadaan', 'Codec', 'Atur'], rows, 'sm:min-w-[640px]') : element('p', 'text-muted', 'Belum ada kamera.'));
  return [picker, info, list, ...buildingPresetPanel()];
}

function cameraRow(workspace, camera) {
  const path = `/api/cameras/${camera.id}`;
  const { text, tone } = cameraStatus(camera, workspace.node);
  const name = cell('font-semibold', camera.name);
  const errText = camera.live_error || camera.last_error;
  if (errText) name.append(element('p', 'text-xs font-normal break-all text-bad', errText));
  const state = element('span', `inline-flex items-center gap-1.5 whitespace-nowrap ${tone === 'good' ? 'text-good' : tone === 'bad' ? 'text-bad' : 'text-muted'}`);
  state.append(dot(tone), text);
  const actions = element('div', 'flex justify-end gap-1');
  actions.append(
    button('Ubah', () => cameraDialog(workspace, camera)),
    act(camera.is_active ? 'Nonaktifkan' : 'Aktifkan', () => save(path, 'PATCH', { is_active: !camera.is_active })),
    act('Hapus', async () => {
      const result = await save(path, 'DELETE');
      if (result?.deactivated) alert('Kamera hanya dinonaktifkan: rekamannya mungkin masih ada di Drive, atau di STB yang mati atau masih mengantre. Coba hapus lagi nanti.');
    }, `Hapus kamera ${camera.name}?`, 'btn-danger'),
  );
  const row = element('tr', '');
  row.append(name, cell('text-muted', camera.code), cell('', state),
    cell('whitespace-nowrap text-muted', [camera.main_codec, camera.sub_codec].filter(Boolean).join(' / ') || 'belum diketahui'), cell('', actions));
  return row;
}

// ---- server & jaringan ----

function formatBytes(n) {
  if (!n) return '0 B';
  if (n >= 1e9) return `${(n / 1e9).toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })} GB`;
  if (n >= 1e6) return `${(n / 1e6).toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })} MB`;
  if (n >= 1e3) return `${(n / 1e3).toLocaleString('id-ID', { maximumFractionDigits: 0 })} KB`;
  return `${n} B`;
}

function formatDuration(sec) {
  if (!sec && sec !== 0) return '-';
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}h ${h}j ${m}m`;
  if (h > 0) return `${h}j ${m}m`;
  if (m > 0) return `${m}m`;
  return `${sec}d`;
}

function metricCard(label, value, sub = '', tone = '') {
  const card = element('div', 'rounded-[10px] bg-night px-3.5 py-3');
  card.append(
    element('div', 'text-xs text-muted', label),
    element('strong', `mt-0.5 block text-lg tabular-nums ${tone}`, value),
  );
  if (sub) card.append(element('div', 'mt-0.5 text-xs text-muted tabular-nums', sub));
  return card;
}

function drawSystem() {
  const sys = data.system;
  if (!sys) return [element('p', 'text-muted', 'Memuat status server...')];
  const { host, live, gateways = [] } = sys;
  const memPct = host.mem_total_bytes ? Math.round((host.mem_used_bytes / host.mem_total_bytes) * 100) : 0;
  const diskUsed = host.disk_total_bytes >= host.disk_free_bytes ? host.disk_total_bytes - host.disk_free_bytes : 0;
  const diskPct = host.disk_total_bytes ? Math.round((diskUsed / host.disk_total_bytes) * 100) : 0;
  const cpuTone = host.cpu_pct >= 85 ? 'text-bad' : host.cpu_pct >= 65 ? 'text-soft' : 'text-good';

  const vpsPanel = element('section', 'panel flex flex-col gap-3 p-4');
  const vpsHead = element('div', 'flex flex-wrap items-center gap-2');
  const updated = new Date(sys.collected_at).toLocaleTimeString('id-ID', { timeStyle: 'medium' });
  vpsHead.append(
    element('h2', 'mr-auto text-[17px] font-bold', 'VPS & Sumber Daya'),
    element('span', 'text-xs text-muted tabular-nums', `Diperbarui ${updated} · otomatis tiap 10d`),
    button('Segarkan', () => reload()),
  );
  const vpsGrid = element('div', 'grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] gap-2.5');
  vpsGrid.append(
    metricCard('CPU', `${host.cpu_pct.toFixed(1)}%`, `${host.cores} vCPU · load ${host.load1.toFixed(2)} / ${host.load5.toFixed(2)} / ${host.load15.toFixed(2)}`, cpuTone),
    metricCard('RAM terpakai', `${memPct}%`, `${formatBytes(host.mem_used_bytes)} / ${formatBytes(host.mem_total_bytes)} (${formatBytes(host.mem_avail_bytes)} bebas)`, memPct >= 85 ? 'text-bad' : ''),
    metricCard('Disk kosong', formatBytes(host.disk_free_bytes), `${diskPct}% terpakai dari ${formatBytes(host.disk_total_bytes)}`, diskPct >= 85 ? 'text-bad' : 'text-good'),
    metricCard('Uptime', formatDuration(host.uptime_seconds), 'Server VPS aktif'),
  );
  vpsPanel.append(vpsHead, vpsGrid);

  const livePanel = element('section', 'panel flex flex-col gap-3 p-4');
  livePanel.append(element('h2', 'text-[17px] font-bold', 'DirectLive NETRA'));
  const liveGrid = element('div', 'grid grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-2.5');
  liveGrid.append(
    metricCard('Stream aktif', `${live.active_total} / ${live.max_total}`, `${live.ffmpeg_count} ffmpeg · ${formatBytes(live.ffmpeg_rss_bytes)} RAM`),
    metricCard('Copy H.264', String(live.active_copy), 'Tanpa transcode (<0,3% CPU)', 'text-good'),
    metricCard('Transcode HEVC', `${live.active_transcode} / ${live.max_transcode}`, '-threads 1 ringan', live.active_transcode >= live.max_transcode ? 'text-bad' : ''),
    metricCard('Bermasalah', String(live.active_error), live.active_error ? 'Cek kamera di tab Gedung' : 'Semua sehat', live.active_error ? 'text-bad' : 'text-good'),
  );
  livePanel.append(liveGrid);

  const gwPanel = element('section', 'panel px-4 pt-3 pb-3.5');
  const gwHead = element('div', 'mb-2 flex flex-wrap items-center gap-2');
  gwHead.append(
    element('h2', 'mr-auto text-[17px] font-bold', 'Gateway WireGuard'),
    element('span', 'text-xs text-muted', sys.wg_available ? 'Data live wg0 + ICMP ping' : 'Data ping aktif (wg0 belum diizinkan baca)'),
  );
  const rows = gateways.map((gw) => {
    const tr = element('tr', '');
    const state = element('span', `inline-flex items-center gap-1.5 whitespace-nowrap ${gw.online ? 'text-good' : 'text-bad'}`);
    state.append(dot(gw.online ? 'good' : 'bad'), gw.online ? 'Online' : 'Offline');
    const netCell = cell('', element('span', 'font-mono text-xs', gw.wireguard_ip));
    if (gw.camera_subnet) netCell.append(element('div', 'font-mono text-xs text-muted', gw.camera_subnet));
    const hs = gw.handshake_age_sec != null ? formatDuration(gw.handshake_age_sec) + ' lalu' : '-';
    const rtt = gw.rtt_ms != null ? `${gw.rtt_ms.toFixed(1)} ms` : '-';
    const traffic = sys.wg_available ? `${formatBytes(gw.rx_bytes)} / ${formatBytes(gw.tx_bytes)}` : '-';
    const cams = `${gw.cameras_live}/${gw.cameras_active} live${gw.cameras_error ? ` · ${gw.cameras_error} gagal` : ''}`;
    tr.append(
      cell('font-semibold', gw.name),
      netCell,
      cell('', state),
      cell('font-mono text-xs tabular-nums', rtt),
      cell('text-xs text-muted tabular-nums', hs),
      cell('text-xs text-muted tabular-nums', traffic),
      cell(`text-xs tabular-nums ${gw.cameras_error ? 'text-bad' : 'text-soft'}`, cams),
    );
    return tr;
  });
  gwPanel.append(gwHead, rows.length ? table(['Gedung', 'IP / Subnet', 'Status', 'Latensi', 'Handshake', 'RX / TX', 'Kamera'], rows, 'sm:min-w-[720px]') : element('p', 'text-muted', 'Belum ada gedung dengan IP WireGuard.'));

  return [vpsPanel, livePanel, gwPanel];
}

function cameraDialog(workspace, camera, prefill = {}) {
  const fields = [
    { name: 'name', label: 'Nama kamera', value: camera?.name ?? prefill.name, required: true },
    ...(camera ? [] : [{ name: 'code', label: 'Kode kamera', value: prefill.code, required: true, hint: 'Huruf kecil, angka, tanda hubung. Tidak bisa diubah.' }]),
    { name: 'ip', label: 'IP kamera (EZVIZ)', value: camera ? '' : (prefill.ip ?? '') },
    { name: 'verify', label: 'Kode verifikasi (di stiker kamera)', type: 'password', hint: 'Alamat video utama dan kedua tersusun sendiri dari IP dan kode ini.' },
    { name: 'rtsp_url', label: 'URL utama', value: camera?.rtsp_url ?? prefill.rtsp_url, advanced: true },
    { name: 'rtsp_sub_url', label: 'URL kedua (untuk live)', value: camera?.rtsp_sub_url ?? prefill.rtsp_sub_url, advanced: true },
  ];
  formDialog(camera ? 'Ubah kamera' : `Kamera baru di ${workspace.name}`, fields, ({ ip, verify, ...values }) => {
    // Kolom URL bisa tersembunyi, jadi kekurangannya dijelaskan di sini, bukan lewat validasi browser.
    if (!values.rtsp_url) throw new Error('Isi IP dan kode verifikasi, atau URL utama di pengaturan lanjutan.');
    return camera ? save(`/api/cameras/${camera.id}`, 'PATCH', values) : save(`/api/workspaces/${workspace.id}/cameras`, 'POST', values);
  }, {
    action: camera ? 'Simpan' : 'Tambah',
    openAdvanced: !!camera || !!prefill.openAdvanced,
    onInput(form, changed) {
      if (changed !== 'ip' && changed !== 'verify') return;
      const urls = ezvizURLs(form.elements.ip.value, form.elements.verify.value);
      if (!urls) return;
      form.elements.rtsp_url.value = urls.main;
      form.elements.rtsp_sub_url.value = urls.sub;
    },
  });
}

function scanDialog(workspace, existingCameras = []) {
  const url = `/api/workspaces/${workspace.id}/scan`;
  const knownHosts = new Set(existingCameras.map((c) => rtspHost(c.rtsp_url)).filter(Boolean));
  const knownPaths = new Set(existingCameras.map((c) => `${rtspHost(c.rtsp_url)}|${String(c.rtsp_url ?? '').split('/Streaming/Channels/')[1] ?? ''}`));
  const form = element('form', 'flex flex-col gap-3 text-sm');

  let mode = 'subnet';
  let lastISAPI = { host: '', user: '', pass: '' };
  const tabs = element('div', 'flex flex-wrap gap-2');
  const subnetTab = element('button', 'btn-primary', 'Scan subnet (554)');
  subnetTab.type = 'button';
  const isapiTab = element('button', 'btn', 'NVR Hikvision (ISAPI)');
  isapiTab.type = 'button';
  tabs.append(subnetTab, isapiTab);

  const subnetBox = element('div', 'flex flex-col gap-2');
  subnetBox.append(element('p', 'text-xs text-muted', 'Memindai port RTSP (554) lewat agen gedung. Hanya menerima subnet IPv4 privat /24 sampai /32.'));
  const subnetInput = element('input', 'field');
  subnetInput.name = 'subnet';
  subnetInput.value = workspace.camera_subnet || guessSubnet(existingCameras);
  subnetInput.placeholder = '192.168.10.0/24';
  const subnetLabel = element('label', 'flex flex-col gap-1.5 font-semibold');
  subnetLabel.append('Subnet kamera (CIDR)', subnetInput);
  subnetBox.append(subnetLabel);

  const isapiBox = element('div', 'flex flex-col gap-2');
  isapiBox.hidden = true;
  isapiBox.append(element('p', 'text-xs text-muted', 'Mengambil daftar channel & nama kamera dari NVR Hikvision lewat HTTP ISAPI (Digest Auth) melalui agen gedung. Kata sandi tidak disimpan di server.'));
  const hostInput = element('input', 'field');
  hostInput.name = 'host';
  hostInput.placeholder = '192.168.10.2';
  const hostLabel = element('label', 'flex flex-col gap-1.5 font-semibold');
  hostLabel.append('IP NVR / kamera (IPv4 privat)', hostInput);
  const portInput = element('input', 'field');
  portInput.name = 'port';
  portInput.type = 'number';
  portInput.value = '80';
  portInput.min = '1';
  portInput.max = '65535';
  const portLabel = element('label', 'flex flex-col gap-1.5 font-semibold');
  portLabel.append('Port HTTP ISAPI', portInput);
  const userInput = element('input', 'field');
  userInput.name = 'user';
  userInput.value = 'admin';
  const userLabel = element('label', 'flex flex-col gap-1.5 font-semibold');
  userLabel.append('Username', userInput);
  const passInput = element('input', 'field');
  passInput.name = 'password';
  passInput.type = 'password';
  const passLabel = element('label', 'flex flex-col gap-1.5 font-semibold');
  passLabel.append('Password', passInput);
  isapiBox.append(hostLabel, portLabel, userLabel, passLabel);

  const start = element('button', 'btn-primary', 'Mulai pindai');
  start.type = 'submit';
  const actions = element('div', 'flex');
  actions.append(start);
  const status = element('p', 'text-sm text-muted', '');
  const results = element('div', 'flex max-h-[40dvh] flex-col gap-1.5 overflow-auto');
  form.append(tabs, subnetBox, isapiBox, actions, status, results);
  const dialog = showDialog(`Pindai kamera di ${workspace.name}`, form);

  const setMode = (next) => {
    mode = next;
    subnetBox.hidden = mode !== 'subnet';
    isapiBox.hidden = mode !== 'isapi';
    subnetTab.className = mode === 'subnet' ? 'btn-primary' : 'btn';
    isapiTab.className = mode === 'isapi' ? 'btn-primary' : 'btn';
    results.replaceChildren();
    status.textContent = '';
  };
  subnetTab.addEventListener('click', () => setMode('subnet'));
  isapiTab.addEventListener('click', () => setMode('isapi'));

  let timer;
  let closed = false;
  let addedCount = 0;
  const previewURLs = new Set();
  const clearPreviews = () => {
    for (const u of previewURLs) URL.revokeObjectURL(u);
    previewURLs.clear();
  };
  const setStatus = (text, tone = 'muted') => {
    status.textContent = text;
    status.className = `text-sm ${tone === 'good' ? 'text-good' : tone === 'bad' ? 'text-bad' : 'text-muted'}`;
  };
  const scanTime = (iso) => {
    if (!iso) return '';
    try {
      return ` (${new Date(iso).toLocaleTimeString('id-ID', { timeZone: workspace.timezone, hour: '2-digit', minute: '2-digit' })})`;
    } catch {
      return '';
    }
  };
  dialog.addEventListener('close', () => {
    closed = true;
    clearTimeout(timer);
    clearPreviews();
    lastISAPI = { host: '', user: '', pass: '' };
    if (addedCount > 0) {
      say(`${addedCount} kamera ditambahkan`);
      reload();
    }
  });

  const renderHosts = (st) => {
    const hosts = st.hosts ?? [];
    const infoByIP = new Map((st.host_info ?? []).map((item) => [item.ip, item]));
    clearPreviews();
    results.replaceChildren();
    if (!hosts.length) {
      setStatus(`Selesai${scanTime(st.updated_at)} — tidak ditemukan perangkat dengan port RTSP (554) terbuka.`, 'muted');
      return;
    }
    const fresh = hosts.filter((ip) => !knownHosts.has(ip));
    const hidden = hosts.length - fresh.length;
    if (!fresh.length) {
      setStatus(`Selesai${scanTime(st.updated_at)} — semua ${hosts.length} perangkat yang ditemukan sudah terdaftar.`, 'muted');
      return;
    }
    setStatus(`Berhasil${scanTime(st.updated_at)} — ditemukan ${fresh.length} perangkat baru${hidden ? ` (${hidden} sudah terdaftar disembunyikan)` : ''}. Isi kode verifikasi untuk lihat gambar atau langsung menambahkan.`, 'good');
    for (const ip of fresh) {
      let registered = false;
      const lastOctet = ip.split('.').pop();
      const info = infoByIP.get(ip) ?? null;
      const model = info?.name || info?.hardware || '';
      const ruijieLabel = [info?.alias, info?.ap_name ? `AP: ${info.ap_name}` : '', (!info?.alias && info?.hostname) ? info.hostname : ''].filter(Boolean).join(' · ');
      const meta = [model, info?.mac ? info.mac.toUpperCase() : ''].filter(Boolean).join(' · ');
      const row = element('div', 'flex flex-col gap-2 rounded-lg bg-night px-3 py-2');
      const top = element('div', 'flex flex-wrap items-center justify-between gap-2');
      const left = element('div', 'flex flex-col');
      const headline = element('div', 'flex items-center gap-2');
      const badge = element('span', `text-xs ${registered ? 'text-muted' : 'text-good'}`, registered ? 'Sudah terdaftar' : 'Baru');
      headline.append(element('span', 'font-mono text-sm font-semibold', ip), badge);
      left.append(headline);
      if (ruijieLabel) left.append(element('span', 'text-xs font-medium text-soft', ruijieLabel));
      if (meta) left.append(element('span', 'font-mono text-xs text-muted', meta));
      const nameInput = element('input', 'field min-w-0 flex-1');
      nameInput.placeholder = 'Nama kamera';
      nameInput.value = info?.alias || info?.ap_name || `Kamera ${lastOctet}`;
      const verifyInput = element('input', 'field min-w-0 flex-1');
      verifyInput.type = 'password';
      verifyInput.placeholder = 'Kode verifikasi EZVIZ';
      verifyInput.autocomplete = 'off';
      const previewWrap = element('div', 'hidden');
      const previewImg = document.createElement('img');
      previewImg.alt = `Cuplikan ${ip}`;
      previewImg.className = 'w-full max-w-[320px] rounded-lg border border-line bg-black object-cover';
      previewWrap.append(previewImg);
      let currentBlobURL = '';
      const rowMsg = element('p', 'text-xs empty:hidden', '');
      const setRowMsg = (text, tone = 'bad') => {
        rowMsg.textContent = text;
        rowMsg.className = `text-xs empty:hidden ${tone === 'good' ? 'text-good' : 'text-bad'}`;
      };

      const previewBtn = button('Lihat gambar', async () => {
        const verify = verifyInput.value.trim();
        if (!verify) {
          setRowMsg('Isi kode verifikasi EZVIZ terlebih dahulu.');
          verifyInput.focus();
          return;
        }
        previewBtn.disabled = true;
        previewBtn.textContent = 'Memuat...';
        setRowMsg('');
        try {
          const res = await fetch(`/api/workspaces/${workspace.id}/scan/preview`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ip, password: verify }),
          });
          if (res.status === 401) throw new Unauthorized();
          if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            throw new Error(data.error === 'preview_busy'
              ? 'Terlalu banyak pratinjau bersamaan, coba sebentar lagi.'
              : 'Gagal mengambil gambar. Pastikan kode verifikasi benar.');
          }
          const blob = await res.blob();
          if (closed) return;
          if (currentBlobURL) {
            URL.revokeObjectURL(currentBlobURL);
            previewURLs.delete(currentBlobURL);
          }
          currentBlobURL = URL.createObjectURL(blob);
          previewURLs.add(currentBlobURL);
          previewImg.src = currentBlobURL;
          previewWrap.className = 'pt-1';
        } catch (err) {
          if (err instanceof Unauthorized) return;
          setRowMsg(err.message);
        } finally {
          previewBtn.disabled = false;
          previewBtn.textContent = 'Lihat gambar';
        }
      });

      const addBtn = button(registered ? 'Tambah lagi' : 'Tambah', async () => {
        const name = nameInput.value.trim();
        const verify = verifyInput.value.trim();
        const code = slugifyCode(name);
        if (!name || !code) {
          setRowMsg('Isi nama kamera yang valid (huruf/angka).');
          nameInput.focus();
          return;
        }
        const urls = ezvizURLs(ip, verify);
        if (!urls) {
          setRowMsg('Isi kode verifikasi EZVIZ terlebih dahulu.');
          verifyInput.focus();
          return;
        }
        addBtn.disabled = true;
        setRowMsg('');
        try {
          await api(`/api/workspaces/${workspace.id}/cameras`, {
            method: 'POST',
            body: { name, code, rtsp_url: urls.main, rtsp_sub_url: urls.sub },
          });
          knownHosts.add(ip);
          registered = true;
          addedCount++;
          verifyInput.value = '';
          badge.textContent = 'Ditambahkan';
          badge.className = 'text-xs text-good';
          addBtn.textContent = 'Tambah lagi';
          addBtn.className = 'btn';
          setRowMsg(`Tersimpan sebagai ${name} (${code}).`, 'good');
        } catch (err) {
          if (err instanceof Unauthorized) return;
          setRowMsg(err.message);
        } finally {
          addBtn.disabled = false;
        }
      }, registered ? '' : 'btn-primary');

      const advancedBtn = button('Lanjutan', () => {
        const name = nameInput.value.trim();
        dialog.close();
        cameraDialog(workspace, null, { ip, name, code: slugifyCode(name), openAdvanced: true });
      });

      const onEnter = (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          addBtn.click();
        }
      };
      nameInput.addEventListener('keydown', onEnter);
      verifyInput.addEventListener('keydown', onEnter);

      const controls = element('div', 'flex flex-wrap items-center gap-2');
      controls.append(nameInput, verifyInput, previewBtn, addBtn);
      top.append(left, advancedBtn);
      row.append(top, controls, previewWrap, rowMsg);
      results.append(row);
    }
  };

  const renderChannels = (st) => {
    results.replaceChildren();
    const channels = st.channels ?? [];
    if (!channels.length) {
      setStatus(`Selesai${scanTime(st.updated_at)} — tidak ada channel kamera yang ditemukan.`, 'muted');
      return;
    }
    const label = st.device_name ? `${st.device_name} (${st.host})` : st.host;
    const fresh = channels.filter((ch) => !knownPaths.has(`${st.host}|${ch.main_id}`));
    const hidden = channels.length - fresh.length;
    if (!fresh.length) {
      setStatus(`Selesai${scanTime(st.updated_at)} — semua ${channels.length} channel di ${label} sudah terdaftar.`, 'muted');
      return;
    }
    setStatus(`Berhasil${scanTime(st.updated_at)} — ditemukan ${fresh.length} channel baru di ${label}${hidden ? ` (${hidden} sudah terdaftar disembunyikan)` : ''}.`, 'good');
    for (const ch of fresh) {
      const registered = false;
      const row = element('div', 'flex items-center justify-between gap-2 rounded-lg bg-night px-3 py-2');
      const left = element('div', 'flex flex-col');
      const top = element('div', 'flex items-center gap-2');
      top.append(element('span', 'text-sm font-semibold', ch.name || `CH ${Math.floor(ch.main_id / 100)}`),
        element('span', `text-xs ${registered ? 'text-muted' : 'text-good'}`, registered ? 'Sudah terdaftar' : 'Baru'));
      left.append(top, element('span', 'font-mono text-xs text-muted', `CH ${Math.floor(ch.main_id / 100)} (${ch.main_id} / ${ch.sub_id})`));
      const pick = button(registered ? 'Tambah lagi' : 'Pilih', () => {
        const host = st.host || lastISAPI.host;
        const user = lastISAPI.user || userInput.value.trim();
        const pass = lastISAPI.pass || passInput.value;
        const urls = hikvisionURLs(host, user, pass, ch.main_id, ch.sub_id);
        dialog.close();
        cameraDialog(workspace, null, {
          name: ch.name || `CH ${Math.floor(ch.main_id / 100)}`,
          code: slugifyCode(ch.name || `ch-${Math.floor(ch.main_id / 100)}`),
          rtsp_url: urls?.main ?? `rtsp://${host}:554/Streaming/Channels/${ch.main_id}`,
          rtsp_sub_url: urls?.sub ?? `rtsp://${host}:554/Streaming/Channels/${ch.sub_id}`,
          openAdvanced: true,
        });
      }, registered ? '' : 'btn-primary');
      row.append(left, pick);
      results.append(row);
    }
  };

  const poll = async (deadline) => {
    if (closed) return;
    try {
      const st = await api(url);
      if (closed) return;
      if (st?.status === 'done') {
        start.disabled = false;
        if (st.mode === 'isapi') {
          if (mode !== 'isapi') setMode('isapi');
          renderChannels(st);
        } else {
          renderHosts(st);
        }
        return;
      }
      if (st?.status === 'error') {
        start.disabled = false;
        setStatus(`Gagal${scanTime(st.updated_at)} — ${st.error || 'Pemindaian gagal.'}`, 'bad');
        return;
      }
      if (st?.status === 'pending') {
        if (Date.now() > deadline) {
          start.disabled = false;
          setStatus('Waktu tunggu habis. Pastikan agen gedung menyala dan terhubung ke jaringan kamera.', 'bad');
          return;
        }
        const target = st.mode === 'isapi' ? st.host : st.subnet;
        setStatus(`Memindai ${target} lewat agen gedung...`, 'muted');
        timer = setTimeout(() => poll(deadline), 2000);
        return;
      }
      start.disabled = false;
      setStatus('');
    } catch (err) {
      if (err instanceof Unauthorized) return;
      start.disabled = false;
      setStatus(err.message, 'bad');
    }
  };

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    results.replaceChildren();
    start.disabled = true;
    setStatus('Mengirim permintaan pindai...', 'muted');
    try {
      let body;
      if (mode === 'isapi') {
        lastISAPI = { host: hostInput.value.trim(), user: userInput.value.trim(), pass: passInput.value };
        body = { mode: 'isapi', host: lastISAPI.host, port: Number(portInput.value) || 80, user: lastISAPI.user, password: lastISAPI.pass };
      } else {
        body = { mode: 'subnet', subnet: subnetInput.value.trim() };
      }
      const st = await api(url, { method: 'POST', body });
      if (closed) return;
      const target = st.mode === 'isapi' ? st.host : st.subnet;
      setStatus(`Memindai ${target} lewat agen gedung...`, 'muted');
      clearTimeout(timer);
      timer = setTimeout(() => poll(Date.now() + 60_000), 2000);
    } catch (err) {
      if (err instanceof Unauthorized) return;
      start.disabled = false;
      setStatus(err.message, 'bad');
    }
  });

  // Tampilkan hasil pindai terakhir bila masih tersimpan.
  poll(Date.now() + 60_000);
}

// ---- kelompok ----

function groupDialog(group) {
  const { workspaces, cameras } = data;
  const edit = group?.id; // contoh siap pakai belum punya id: tetap dibuat baru
  formDialog(edit ? 'Ubah kelompok' : 'Kelompok baru', [
    { name: 'name', label: 'Nama kelompok', value: group?.name, required: true, hint: 'Contoh: Parkir, atau Lantai 1 gedung SD.' },
    {
      name: 'camera_ids', label: 'Kamera', type: 'checks', value: group?.camera_ids,
      sections: workspaces.map((w, i) => [w.name, cameras[i].map((c) => [c.id, c.name])]),
    },
  ], (values) => (edit ? save(`/api/groups/${edit}`, 'PATCH', values) : save('/api/groups', 'POST', values)),
  { action: edit ? 'Simpan' : 'Buat kelompok', note: 'Yang punya akses ke kelompok ini melihat semua kamera yang dicentang.' });
}

function presetPanel() {
  const { workspaces, cameras, groups } = data;
  const presets = suggestGroups(workspaces, cameras, groups);
  if (!presets.length) return [];
  const panel = element('section', 'panel flex flex-col gap-2.5 p-4');
  const list = element('div', 'flex flex-wrap gap-2');
  list.append(...presets.map((p) =>
    button(p.camera_ids.length ? `${p.name} · ${p.camera_ids.length} kamera` : p.name, () => groupDialog(p))));
  panel.append(element('h2', 'text-[17px] font-bold', 'Kelompok siap pakai'),
    element('p', 'text-muted', 'Pilih satu. Kamera yang namanya cocok sudah dicentang, tinggal periksa lalu simpan. Contoh nama kamera: parkir-motor, gerbang-depan, kelas-7a.'),
    list);
  return [panel];
}

function drawGroups() {
  const { workspaces, cameras, groups } = data;
  if (!groups.length) return [element('p', 'text-muted', 'Belum ada kelompok. Kelompok adalah daftar kamera dari gedung mana saja, untuk disaring dan dibagikan sekaligus.'), ...presetPanel()];
  const names = new Map(workspaces.flatMap((w, i) => cameras[i].map((c) => [c.id, `${w.name} / ${c.name}`])));
  const cards = groups.map((group) => {
    const panel = element('section', 'panel flex flex-col gap-2.5 p-4');
    const head = element('div', 'flex flex-wrap items-center gap-2');
    head.append(element('h2', 'mr-auto text-[17px] font-bold', `${group.name} (${group.camera_ids.length})`),
      button('Ubah', () => groupDialog(group)),
      act('Hapus', () => save(`/api/groups/${group.id}`, 'DELETE'),
        `Hapus kelompok ${group.name}? Kameranya tetap ada, tetapi akses lewat kelompok ini hilang.`, 'btn-danger'));
    const list = element('div', 'flex flex-wrap gap-1.5');
    list.append(...group.camera_ids.map((id) => element('span', 'rounded-full bg-raised px-3 py-1 text-xs', names.get(id) ?? `Kamera ${id}`)));
    panel.append(head, group.camera_ids.length ? list : element('p', 'text-muted', 'Belum ada kamera.'));
    return panel;
  });
  return [...cards, ...presetPanel()];
}

// ---- bagikan akses ----

function permissionDialog() {
  const { workspaces, cameras, groups } = data;
  const targets = [
    ...(groups.length ? [['g', 'Kelompok kamera']] : []),
    ...workspaces.flatMap((w, i) => [
      [`w:${w.id}`, `${w.name} (semua kamera)`],
      ...cameras[i].map((c) => [`c:${c.id}`, `${w.name} / ${c.name}`]),
    ]),
  ];
  const [kind, id] = (target ?? targets[0]?.[0] ?? '').split(':');
  const first = kind === 'g' ? 'g' : `${kind}:${id}`;
  const roles = [['viewer', 'Penonton'], ...(me.is_super_admin ? [['admin', 'Admin gedung']] : [])];
  formDialog('Beri akses', [
    { name: 'email', label: 'Email akun', type: 'email', required: true, hint: 'Akunnya harus sudah dibuat di Akun user.' },
    { name: 'target', label: 'Untuk', options: targets, value: first, required: true },
    ...(groups.length ? [{
      name: 'group_ids', label: 'Kelompok', type: 'checks', value: id && kind === 'g' ? [Number(id)] : [], hidden: first !== 'g',
      sections: [['Boleh lebih dari satu', groups.map((g) => [g.id, `${g.name} (${g.camera_ids.length} kamera)`])]],
    }] : []),
    { name: 'role', label: 'Peran', options: roles },
    { name: 'can_download', label: 'Boleh mengunduh rekaman', type: 'checkbox' },
  ], async ({ target: key, group_ids: picked, ...values }) => {
    const scopes = grantScopes(key, picked);
    if (!scopes.length) throw new Error('Centang minimal satu kelompok.');
    // Satu kiriman per sasaran. Memberi ulang aman, jadi bila gagal di tengah cukup disimpan lagi.
    for (const where of scopes) await api('/api/permissions', { method: 'PUT', body: { ...values, ...where } });
    target = key === 'g' ? `g:${picked[0]}` : key;
    say('Tersimpan');
    await reload();
  }, {
    action: 'Beri akses',
    note: 'Untuk satu kamera atau kelompok, peran selalu penonton.',
    onInput(form, changed) {
      if (changed !== 'target') return;
      const checks = form.querySelector('fieldset');
      if (checks) checks.hidden = form.elements.namedItem('target').value !== 'g';
    },
  });
}

function drawSharing() {
  const { workspaces, cameras, groups, permissions } = data;
  if (!workspaces.length) return [element('p', 'text-muted', 'Belum ada gedung.')];
  const targets = shareTargets(workspaces, cameras, permissions, target, groups);
  if (!targets.some((t) => t.key === target)) target = targets[0].key;

  const layout = element('div', 'flex flex-wrap items-start gap-3');
  const menu = element('section', 'panel flex min-w-0 flex-[1_1_220px] flex-col gap-1 p-2.5');
  menu.setAttribute('aria-label', 'Apa yang dibagikan');
  menu.append(element('p', 'px-2 py-1 text-xs text-muted', 'Apa yang dibagikan'));
  for (const item of targets) {
    const b = element('button', 'row whitespace-normal', item.name);
    b.type = 'button';
    b.setAttribute('aria-pressed', String(item.key === target));
    b.addEventListener('click', () => {
      target = item.key;
      say('');
      render();
    });
    menu.append(b);
  }

  const panel = element('section', 'panel min-w-0 flex-[3_1_440px] p-4');
  panel.append(
    element('h2', 'mb-1 text-[17px] font-bold', `Bisa melihat: ${targets.find((t) => t.key === target).name}`),
    element('p', 'mb-2.5 text-muted', 'Hanya orang yang punya akun di sini. Tidak ada tautan untuk umum. Super Admin selalu bisa melihat semuanya.'),
  );
  const rows = shareRows(target, workspaces, cameras, permissions, groups);
  panel.append(...rows.map(accessRow));
  if (!rows.length) panel.append(element('p', 'border-t border-line py-3 text-muted', 'Belum ada yang diberi akses.'));
  layout.append(menu, panel);
  return [layout];
}

const ORIGINS = { kelompok: 'kelompok ini', gedung: 'gedung ini', kamera: 'kamera ini saja', warisan: 'dari akses gedung' };

function accessRow(p) {
  const row = element('div', 'flex flex-wrap items-center gap-3 border-t border-line py-3');
  const avatar = element('span', 'avatar size-[38px]', p.name.slice(0, 1));
  avatar.setAttribute('aria-hidden', 'true');
  const who = element('span', 'min-w-0 flex-[1_1_180px]');
  who.append(element('strong', 'block truncate', p.name), element('span', 'block truncate text-xs text-muted', `${p.email} · ${p.via ? `dari kelompok ${p.via}` : ORIGINS[p.origin]}`));
  const admin = p.role === 'admin';
  row.append(avatar, who, element('span', 'rounded-full bg-raised px-3 py-1 text-xs', admin ? 'Admin gedung' : 'Penonton'));

  const where = p.group_id ? { group_id: p.group_id } : p.camera_id ? { camera_id: p.camera_id } : { workspace_id: p.workspace_id };
  // Izin warisan diatur di gedung atau kelompoknya; peran admin gedung hanya diatur Super Admin.
  const locked = p.origin === 'warisan' || (admin && !me.is_super_admin);
  const download = p.can_download || admin;
  if (locked || admin) {
    row.append(element('span', 'text-xs text-muted', download ? 'Boleh unduh' : 'Hanya lihat'));
  } else {
    const toggle = act(download ? 'Boleh unduh' : 'Hanya lihat',
      () => save('/api/permissions', 'PUT', { email: p.email, role: p.role, can_download: !download, ...where }),
      undefined, download ? 'border-accent bg-accent text-white hover:bg-accent' : 'text-soft');
    toggle.setAttribute('aria-pressed', String(download));
    row.append(toggle);
  }
  if (!locked) {
    const query = new URLSearchParams({ user_id: p.user_id, ...where });
    row.append(act('Cabut', () => save(`/api/permissions?${query}`, 'DELETE'), `Cabut izin ${p.email}?`, 'btn-danger'));
  }
  return row;
}

// ---- akun user ----

function userFields(user) {
  return [
    { name: 'name', label: 'Nama', value: user?.name, required: true },
    { name: 'email', label: 'Email', type: 'email', value: user?.email, required: true },
  ];
}

const passwordField = { name: 'password', label: 'Kata sandi', type: 'password', required: true, hint: 'Minimal 12 karakter.' };

function addUser() {
  formDialog('Akun baru', [...userFields(), passwordField, { name: 'is_super_admin', label: 'Super Admin (boleh semuanya)', type: 'checkbox' }],
    (values) => save('/api/users', 'POST', values),
    { action: 'Buat akun', note: 'Sesudah akun dibuat, beri akses kamera di Bagikan akses.' });
}

async function userDevices(user) {
  const error = element('p', 'text-bad empty:hidden');
  const list = await deviceList(`/api/users/${user.id}/devices`, (err) => { error.textContent = err.message; });
  showDialog(`Perangkat ${user.name}`, list, error);
}

function drawUsers() {
  const names = new Map(data.workspaces.map((w) => [w.id, w.name]));
  const rows = data.users.map((user) => {
    const url = `/api/users/${user.id}`;
    const self = user.email === me.email;
    const actions = element('div', 'flex flex-wrap justify-end gap-1');
    actions.append(
      button('Ubah', () => formDialog('Ubah user', userFields(user), (v) => save(url, 'PATCH', v))),
      button('Kata sandi', () => formDialog(`Kata sandi ${user.name}`, [passwordField], (v) => save(url, 'PATCH', v))),
      act('Perangkat', () => userDevices(user)),
    );
    if (!self) {
      actions.append(
        act(user.is_super_admin ? 'Cabut Super Admin' : 'Jadikan Super Admin', () => save(url, 'PATCH', { is_super_admin: !user.is_super_admin }),
          `Ubah peran ${user.email}?`),
        act(user.disabled ? 'Aktifkan' : 'Nonaktifkan', () => save(url, 'PATCH', { disabled: !user.disabled })),
        act('Hapus', () => save(url, 'DELETE'), `Hapus user ${user.email}? Izin dan perangkatnya ikut terhapus.`, 'btn-danger'),
      );
    }
    const role = cell('', roleText(user, data.permissions, names));
    const groups = userGroups(user, data.permissions, data.groups);
    if (groups.length) role.append(element('span', 'block text-xs text-muted', `Kelompok: ${groups.join(', ')}`));
    const row = element('tr', '');
    row.append(
      cell('font-semibold', self ? `${user.name} (Anda)` : user.name),
      cell('text-soft', user.email),
      role,
      cell(user.disabled ? 'text-muted' : 'text-good', user.disabled ? 'Nonaktif' : 'Aktif'),
      cell('', actions),
    );
    return row;
  });
  const panel = element('section', 'panel px-4 pt-1.5 pb-3.5');
  panel.append(table(['Nama', 'Email', 'Peran', 'Keadaan', 'Atur'], rows, 'sm:min-w-[760px]'));
  return [panel];
}
