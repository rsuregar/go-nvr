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
};

let me;
let section = 'kelola';
let building = null; // id gedung yang sedang dibuka
let target = null; // sasaran yang sedang dilihat di Bagikan akses
let selectedCameras = new Set(); // id kamera yang dicentang untuk jeda/aktifkan massal
let data = { workspaces: [], cameras: [], groups: [], permissions: [], users: [] };
let request = 0; // untuk mengabaikan muatan lama

// Muatan yang belum selesai tidak boleh menggambar di atas halaman lain (Perangkat memakai wadah yang sama).
export function leaveManage() {
  request++;
  selectedCameras.clear();
}

export async function loadManage(user, next) {
  me = user;
  if (next !== section) say('');
  section = next;
  const current = ++request;
  $('manage-error').textContent = '';
  $('manage-title').textContent = SECTIONS[section].title;
  $('manage-add').textContent = SECTIONS[section].add;
  $('manage-add').hidden = true;
  try {
    const workspaces = (await api('/api/workspaces')).filter((w) => w.can_manage);
    const [cameras, groups, permissions, users] = await Promise.all([
      Promise.all(workspaces.map((w) => api(`/api/workspaces/${w.id}/cameras`))),
      me.is_super_admin ? api('/api/groups') : [],
      api('/api/permissions'),
      me.is_super_admin ? api('/api/users') : [],
    ]);
    if (current !== request) return;
    data = { workspaces, cameras, groups, permissions, users };
    render();
  } catch (err) {
    report(err);
  }
}

function render() {
  const draw = { kelola: drawBuildings, kelompok: drawGroups, bagikan: drawSharing, akun: drawUsers }[section];
  $('manage-body').replaceChildren(...draw());
  $('manage-add').hidden = (section !== 'bagikan' && !me.is_super_admin) || (section === 'bagikan' && !data.workspaces.length);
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

const pauseNote = 'Kamera berhenti merekam dan menyiarkan live dalam ≤ 1 menit. Rekaman lama tetap aman dan yang sudah di antrean unggah tetap diselesaikan.';

async function bulkActive(body, isActive) {
  const result = await api('/api/cameras/active', { method: 'POST', body: { ...body, is_active: isActive } });
  const count = result?.updated ?? 0;
  say(count ? `${count} kamera ${isActive ? 'diaktifkan' : 'dijeda'}` : 'Tidak ada kamera yang perlu diubah');
  selectedCameras.clear();
  await reload();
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
  head.append(...headers.map((h) => {
    if (typeof h === 'string') return element('th', '', h);
    const th = element('th', '');
    th.append(h);
    return th;
  }));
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
  const cards = [
    ['STB', node ? (node.online ? 'Hidup' : 'Mati') : 'Belum terhubung', node ? (node.online ? 'text-good' : 'text-bad') : 'text-muted'],
    ['Disk sisa', node?.disk_total ? `${gigabytes(node.disk_free)} dari ${gigabytes(node.disk_total)}` : '-'],
    ['Antrean unggah', node ? String(node.queue) : '-'],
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

function nodeText(node, timeZone) {
  if (!node) return 'STB belum pernah terhubung.';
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

function allBuildingsPausePanel() {
  const { workspaces, cameras } = data;
  if (!me.is_super_admin || workspaces.length < 2) return [];
  const all = cameras.flat();
  if (!all.length) return [];
  const activeCount = all.filter((c) => c.is_active).length;
  const pausedCount = all.length - activeCount;
  const panel = element('section', 'panel flex flex-col gap-2.5 p-4');
  const actions = element('div', 'flex flex-wrap gap-2');
  if (activeCount > 0) {
    actions.append(act('Jeda semua gedung', () => bulkActive({ all: true }, false),
      `Jeda ${activeCount} kamera aktif di seluruh ${workspaces.length} gedung? ${pauseNote}`, 'btn-danger'));
  }
  if (pausedCount > 0) {
    actions.append(act('Aktifkan semua gedung', () => bulkActive({ all: true }, true),
      `Aktifkan ${pausedCount} kamera nonaktif di seluruh ${workspaces.length} gedung?`));
  }
  panel.append(
    element('h2', 'text-[17px] font-bold', 'Jeda massal semua gedung'),
    element('p', 'text-xs text-muted', `${activeCount} aktif · ${pausedCount} dijeda dari ${all.length} kamera di ${workspaces.length} gedung.`),
    actions,
  );
  return [panel];
}

function drawBuildings() {
  const { workspaces, cameras } = data;
  if (!workspaces.length) return [element('p', 'text-muted', 'Belum ada gedung.'), ...buildingPresetPanel()];
  if (!workspaces.some((w) => w.id === building)) building = workspaces[0].id;
  const i = workspaces.findIndex((w) => w.id === building);
  const workspace = workspaces[i];
  const camList = cameras[i];
  const url = `/api/workspaces/${workspace.id}`;

  // Buang pilihan yang tidak lagi ada di gedung ini.
  const camIDs = new Set(camList.map((c) => c.id));
  for (const id of selectedCameras) {
    if (!camIDs.has(id)) selectedCameras.delete(id);
  }

  const picker = chips(workspaces.map((w, n) => [w.id, `${w.name} · ${cameras[n].length}`]), building, (id) => {
    building = id;
    selectedCameras.clear();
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
  info.append(head, nodeCards(workspace), element('p', 'text-xs text-muted', nodeText(workspace.node, workspace.timezone)));

  const activeCount = camList.filter((c) => c.is_active).length;
  const pausedCount = camList.length - activeCount;

  const list = element('section', 'panel px-4 pt-1.5 pb-3.5');
  const listHead = element('div', 'flex flex-wrap items-center gap-2.5 py-2.5');
  listHead.append(element('h2', 'mr-auto text-base font-bold',
    pausedCount ? `Kamera (${camList.length} · ${pausedCount} dijeda)` : `Kamera (${camList.length})`));
  if (activeCount > 0) {
    listHead.append(act('Jeda semua', () => bulkActive({ workspace_id: workspace.id }, false),
      `Jeda ${activeCount} kamera aktif di ${workspace.name}? ${pauseNote}`));
  }
  if (pausedCount > 0) {
    listHead.append(act('Aktifkan semua', () => bulkActive({ workspace_id: workspace.id }, true),
      `Aktifkan ${pausedCount} kamera nonaktif di ${workspace.name}?`));
  }
  const scan = button('Pindai kamera', () => scanDialog(workspace, camList));
  const add = element('button', 'btn-primary', '+ Tambah kamera');
  add.type = 'button';
  add.addEventListener('click', () => cameraDialog(workspace));
  listHead.append(scan, add);

  const bulkBar = element('div', 'mb-2 flex flex-wrap items-center gap-2 rounded-[10px] bg-night px-3 py-2 text-sm');
  const selectAll = element('input', 'size-[18px] accent-accent');
  selectAll.type = 'checkbox';
  selectAll.setAttribute('aria-label', 'Pilih semua kamera');
  const rowBoxes = [];

  const syncSelection = () => {
    const picked = camList.filter((c) => selectedCameras.has(c.id));
    selectAll.checked = camList.length > 0 && picked.length === camList.length;
    selectAll.indeterminate = picked.length > 0 && picked.length < camList.length;
    for (const [id, box] of rowBoxes) box.checked = selectedCameras.has(id);
    bulkBar.hidden = picked.length === 0;
    if (!picked.length) return;
    const pickedActive = picked.filter((c) => c.is_active).length;
    const pickedPaused = picked.length - pickedActive;
    const pickedIDs = picked.map((c) => c.id);
    const items = [element('span', 'mr-auto font-semibold', `${picked.length} kamera dipilih`)];
    if (pickedActive > 0) {
      items.push(act('Jeda pilihan', () => bulkActive({ camera_ids: pickedIDs }, false),
        `Jeda ${pickedActive} kamera aktif yang dipilih? ${pauseNote}`));
    }
    if (pickedPaused > 0) {
      items.push(act('Aktifkan pilihan', () => bulkActive({ camera_ids: pickedIDs }, true),
        `Aktifkan ${pickedPaused} kamera nonaktif yang dipilih?`));
    }
    items.push(button('Batal pilih', () => {
      selectedCameras.clear();
      syncSelection();
    }));
    bulkBar.replaceChildren(...items);
  };

  selectAll.addEventListener('change', () => {
    if (selectAll.checked) {
      for (const c of camList) selectedCameras.add(c.id);
    } else {
      selectedCameras.clear();
    }
    syncSelection();
  });

  const rows = camList.map((camera) => {
    const { row, box } = cameraRow(workspace, camera, syncSelection);
    rowBoxes.push([camera.id, box]);
    return row;
  });
  syncSelection();
  list.append(listHead, bulkBar,
    rows.length ? table([selectAll, 'Nama', 'Kode', 'Keadaan', 'Codec', 'Atur'], rows, 'sm:min-w-[640px]') : element('p', 'text-muted', 'Belum ada kamera.'));
  return [picker, info, list, ...allBuildingsPausePanel(), ...buildingPresetPanel()];
}

function cameraRow(workspace, camera, onSelectChange) {
  const path = `/api/cameras/${camera.id}`;
  const { text, tone } = cameraStatus(camera, workspace.node);
  const box = element('input', 'size-[18px] accent-accent');
  box.type = 'checkbox';
  box.checked = selectedCameras.has(camera.id);
  box.setAttribute('aria-label', `Pilih ${camera.name}`);
  box.addEventListener('change', () => {
    if (box.checked) selectedCameras.add(camera.id);
    else selectedCameras.delete(camera.id);
    onSelectChange();
  });
  const name = cell('font-semibold', camera.name);
  if (camera.last_error) name.append(element('p', 'text-xs font-normal break-all text-bad', camera.last_error));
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
  row.append(cell('', box), name, cell('text-muted', camera.code), cell('', state),
    cell('whitespace-nowrap text-muted', [camera.main_codec, camera.sub_codec].filter(Boolean).join(' / ') || 'belum diketahui'), cell('', actions));
  return { row, box };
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
  subnetInput.value = guessSubnet(existingCameras);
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
    lastISAPI = { host: '', user: '', pass: '' };
    if (addedCount > 0) {
      say(`${addedCount} kamera ditambahkan`);
      reload();
    }
  });

  const renderHosts = (st) => {
    const hosts = st.hosts ?? [];
    results.replaceChildren();
    if (!hosts.length) {
      setStatus(`Selesai${scanTime(st.updated_at)} — tidak ditemukan perangkat dengan port RTSP (554) terbuka.`, 'muted');
      return;
    }
    setStatus(`Berhasil${scanTime(st.updated_at)} — ditemukan ${hosts.length} perangkat. Isi kode verifikasi untuk langsung menambahkan.`, 'good');
    for (const ip of hosts) {
      let registered = knownHosts.has(ip);
      const lastOctet = ip.split('.').pop();
      const row = element('div', 'flex flex-col gap-2 rounded-lg bg-night px-3 py-2');
      const top = element('div', 'flex flex-wrap items-center justify-between gap-2');
      const left = element('div', 'flex items-center gap-2');
      const badge = element('span', `text-xs ${registered ? 'text-muted' : 'text-good'}`, registered ? 'Sudah terdaftar' : 'Baru');
      left.append(element('span', 'font-mono text-sm font-semibold', ip), badge);
      const nameInput = element('input', 'field min-w-0 flex-1');
      nameInput.placeholder = 'Nama kamera';
      nameInput.value = `Kamera ${lastOctet}`;
      const verifyInput = element('input', 'field min-w-0 flex-1');
      verifyInput.type = 'password';
      verifyInput.placeholder = 'Kode verifikasi EZVIZ';
      verifyInput.autocomplete = 'off';
      const rowMsg = element('p', 'text-xs empty:hidden', '');
      const setRowMsg = (text, tone = 'bad') => {
        rowMsg.textContent = text;
        rowMsg.className = `text-xs empty:hidden ${tone === 'good' ? 'text-good' : 'text-bad'}`;
      };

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
      controls.append(nameInput, verifyInput, addBtn);
      top.append(left, advancedBtn);
      row.append(top, controls, rowMsg);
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
    setStatus(`Berhasil${scanTime(st.updated_at)} — ditemukan ${channels.length} channel di ${label}.`, 'good');
    for (const ch of channels) {
      const registered = knownPaths.has(`${st.host}|${ch.main_id}`);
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
  const camMap = new Map(workspaces.flatMap((w, i) => cameras[i].map((c) => [c.id, { ...c, label: `${w.name} / ${c.name}` }])));
  const cards = groups.map((group) => {
    const members = group.camera_ids.map((id) => camMap.get(id)).filter(Boolean);
    const activeCount = members.filter((c) => c.is_active).length;
    const pausedCount = members.length - activeCount;
    const panel = element('section', 'panel flex flex-col gap-2.5 p-4');
    const head = element('div', 'flex flex-wrap items-center gap-2');
    const title = pausedCount
      ? `${group.name} (${group.camera_ids.length} · ${pausedCount} dijeda)`
      : `${group.name} (${group.camera_ids.length})`;
    head.append(element('h2', 'mr-auto text-[17px] font-bold', title));
    if (activeCount > 0) {
      head.append(act('Jeda kelompok', () => bulkActive({ group_id: group.id }, false),
        `Jeda ${activeCount} kamera aktif di kelompok ${group.name}? ${pauseNote}`));
    }
    if (pausedCount > 0) {
      head.append(act('Aktifkan kelompok', () => bulkActive({ group_id: group.id }, true),
        `Aktifkan ${pausedCount} kamera nonaktif di kelompok ${group.name}?`));
    }
    head.append(
      button('Ubah', () => groupDialog(group)),
      act('Hapus', () => save(`/api/groups/${group.id}`, 'DELETE'),
        `Hapus kelompok ${group.name}? Kameranya tetap ada, tetapi akses lewat kelompok ini hilang.`, 'btn-danger'));
    const list = element('div', 'flex flex-wrap gap-1.5');
    list.append(...group.camera_ids.map((id) => {
      const cam = camMap.get(id);
      const text = cam ? (cam.is_active ? cam.label : `${cam.label} (dijeda)`) : `Kamera ${id}`;
      return element('span', `rounded-full bg-raised px-3 py-1 text-xs${cam && !cam.is_active ? ' text-muted' : ''}`, text);
    }));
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
