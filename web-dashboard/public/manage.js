// Halaman Kelola: gedung, kamera, user, dan izin.
import { $, api, element, button, statusBadge, formDialog, showSecret, Unauthorized } from './ui.js';
import { ezvizURLs } from './status.js';
import { deviceList } from './devices.js';

let me;
let request = 0; // untuk mengabaikan muatan lama

export async function loadManage(user) {
  me = user;
  const current = ++request;
  $('manage-error').textContent = '';
  try {
    const workspaces = (await api('/api/workspaces')).filter((w) => w.can_manage);
    const [cameras, permissions, users] = await Promise.all([
      Promise.all(workspaces.map((w) => api(`/api/workspaces/${w.id}/cameras`))),
      api('/api/permissions'),
      me.is_super_admin ? api('/api/users') : [],
    ]);
    if (current !== request) return;
    renderBuildings(workspaces, cameras);
    renderPermissions(workspaces, cameras, permissions);
    renderUsers(users);
  } catch (err) {
    report(err);
  }
}

function report(err) {
  if (!(err instanceof Unauthorized)) $('manage-error').textContent = err.message;
}

const reload = () => loadManage(me);

// save menjalankan perubahan lalu memuat ulang halaman.
async function save(path, method, body) {
  const result = await api(path, { method, body });
  await reload();
  return result;
}

// act: tombol tanpa form, dengan konfirmasi bila diminta.
function act(label, run, question) {
  return button(label, async () => {
    if (question && !confirm(question)) return;
    try {
      await run();
    } catch (err) {
      report(err);
    }
  });
}

const gigabytes = (bytes) => `${(bytes / 1e9).toFixed(1)} GB`;

function nodeText(node, timeZone) {
  if (!node) return 'STB belum pernah terhubung.';
  const seen = new Intl.DateTimeFormat('id-ID', { timeZone, dateStyle: 'medium', timeStyle: 'short' }).format(new Date(node.last_seen_at));
  const parts = [`STB ${node.online ? 'hidup' : 'mati'}`, `terakhir ${seen}`];
  if (node.disk_total) parts.push(`disk sisa ${gigabytes(node.disk_free)} dari ${gigabytes(node.disk_total)}`);
  parts.push(`antrean ${node.queue}`, `terbuang ${node.dropped}`, `rusak ${node.bad}`);
  if (node.local_ips?.length) parts.push(`IP ${node.local_ips.join(', ')}`);
  return parts.join(' · ');
}

// ---- gedung dan kamera ----

function buildingFields(workspace) {
  return [
    { name: 'name', label: 'Nama gedung', value: workspace?.name, required: true },
    { name: 'timezone', label: 'Zona waktu', value: workspace?.timezone ?? 'Asia/Jakarta', required: true },
    { name: 'wireguard_ip', label: 'IP WireGuard STB (untuk live)', value: workspace?.wireguard_ip, hint: 'Contoh 10.10.0.11. Hanya alamat ini yang boleh menyiarkan untuk gedung ini.' },
  ];
}

const keyHint = 'Isi "edge_key" di berkas pengaturan agen STB. Kunci tidak bisa dilihat lagi.';

function addBuilding() {
  formDialog('Gedung baru', [
    { name: 'slug', label: 'Slug', required: true, hint: 'Huruf kecil, angka, tanda hubung. Tidak bisa diubah.' },
    ...buildingFields(),
  ], async (values) => {
    const created = await save('/api/workspaces', 'POST', values);
    showSecret('Kunci STB', created.edge_key, keyHint);
  });
}

function renderBuildings(workspaces, cameras) {
  const cards = workspaces.map((workspace, i) => {
    const url = `/api/workspaces/${workspace.id}`;
    const card = element('section', 'rounded-lg border border-zinc-800 bg-zinc-900 p-3');
    const head = element('div', 'flex flex-wrap items-center gap-2');
    head.append(element('h3', 'mr-auto font-semibold', `${workspace.name} (${workspace.slug})`));
    if (me.is_super_admin) {
      head.append(
        button('Ubah', () => formDialog('Ubah gedung', buildingFields(workspace), (v) => save(url, 'PATCH', v))),
        act('Kunci STB baru', async () => {
          const { edge_key } = await api(`${url}/edge-key`, { method: 'POST', body: {} });
          showSecret('Kunci STB baru', edge_key, keyHint);
        }, `Kunci lama langsung mati dan STB ${workspace.name} berhenti terhubung sampai kuncinya diganti. Lanjut?`),
        act('Hapus', () => save(url, 'DELETE'), `Hapus gedung ${workspace.name}?`),
      );
    }
    head.append(button('Tambah kamera', () => cameraDialog(workspace)));
    card.append(head, element('p', 'mt-1 text-xs text-zinc-500', nodeText(workspace.node, workspace.timezone)));

    const list = element('ul', 'mt-2 divide-y divide-zinc-800');
    for (const camera of cameras[i]) {
      const item = element('li', 'flex flex-wrap items-center gap-2 py-2');
      const text = element('div', 'min-w-0 flex-1');
      const name = element('p', 'flex flex-wrap items-center gap-2');
      name.append(element('span', '', `${camera.name} (${camera.code})`), statusBadge(camera, workspace.node));
      const codec = [camera.main_codec, camera.sub_codec].filter(Boolean).join(' / ');
      text.append(name, element('p', 'text-xs text-zinc-500', codec ? `codec ${codec}` : 'codec belum diketahui'));
      if (camera.last_error) text.append(element('p', 'text-xs break-all text-red-400', camera.last_error));
      const path = `/api/cameras/${camera.id}`;
      item.append(
        text,
        button('Ubah', () => cameraDialog(workspace, camera)),
        act(camera.is_active ? 'Nonaktifkan' : 'Aktifkan', () => save(path, 'PATCH', { is_active: !camera.is_active })),
        act('Hapus', async () => {
          const result = await save(path, 'DELETE');
          if (result?.deactivated) alert('Kamera hanya dinonaktifkan: rekamannya mungkin masih ada di Drive, atau di STB yang mati atau masih mengantre. Coba hapus lagi nanti.');
        }, `Hapus kamera ${camera.name}?`),
      );
      list.append(item);
    }
    if (!cameras[i].length) list.append(element('li', 'py-2 text-zinc-400', 'Belum ada kamera.'));
    card.append(list);
    return card;
  });
  if (!cards.length) cards.push(element('p', 'text-zinc-400', 'Belum ada gedung.'));
  $('buildings').replaceChildren(...cards);
  $('add-building').hidden = !me.is_super_admin;
}

function cameraDialog(workspace, camera) {
  const fields = [
    { name: 'name', label: 'Nama kamera', value: camera?.name, required: true },
    ...(camera ? [] : [{ name: 'code', label: 'Kode kamera', required: true, hint: 'Huruf kecil, angka, tanda hubung. Tidak bisa diubah.' }]),
    { name: 'ip', label: 'IP kamera (EZVIZ)', hint: 'Isi IP dan kode verifikasi, URL tersusun sendiri.' },
    { name: 'verify', label: 'Kode verifikasi (di stiker kamera)' },
    { name: 'rtsp_url', label: 'URL utama', value: camera?.rtsp_url, required: true },
    { name: 'rtsp_sub_url', label: 'URL kedua (untuk live)', value: camera?.rtsp_sub_url },
  ];
  formDialog(camera ? 'Ubah kamera' : `Kamera baru di ${workspace.name}`, fields, ({ ip, verify, ...values }) =>
    camera ? save(`/api/cameras/${camera.id}`, 'PATCH', values) : save(`/api/workspaces/${workspace.id}/cameras`, 'POST', values), {
    onInput(form, changed) {
      if (changed !== 'ip' && changed !== 'verify') return;
      const urls = ezvizURLs(form.elements.ip.value, form.elements.verify.value);
      if (!urls) return;
      form.elements.rtsp_url.value = urls.main;
      form.elements.rtsp_sub_url.value = urls.sub;
    },
  });
}

// ---- izin ----

function permissionDialog(workspaces, cameras) {
  const targets = workspaces.flatMap((w, i) => [
    [`workspace_id:${w.id}`, `${w.name} (semua kamera)`],
    ...cameras[i].map((c) => [`camera_id:${c.id}`, `${w.name} - ${c.name}`]),
  ]);
  const roles = [['viewer', 'Penonton'], ...(me.is_super_admin ? [['admin', 'Admin gedung']] : [])];
  formDialog('Beri izin', [
    { name: 'email', label: 'Email user', type: 'email', required: true },
    { name: 'target', label: 'Untuk', options: targets, required: true },
    { name: 'role', label: 'Peran', options: roles, hint: 'Untuk satu kamera, peran selalu penonton.' },
    { name: 'can_download', label: 'Boleh mengunduh rekaman', type: 'checkbox' },
  ], ({ target, ...values }) => {
    const [key, id] = target.split(':');
    return save('/api/permissions', 'PUT', { ...values, [key]: Number(id) });
  });
}

function renderPermissions(workspaces, cameras, permissions) {
  const names = new Map();
  workspaces.forEach((w, i) => {
    names.set(`w${w.id}`, `${w.name} (semua kamera)`);
    for (const c of cameras[i]) names.set(`c${c.id}`, `${w.name} - ${c.name}`);
  });
  const items = permissions.map((p) => {
    const item = element('li', 'flex flex-wrap items-center gap-2 py-2');
    const target = names.get(p.camera_id ? `c${p.camera_id}` : `w${p.workspace_id}`);
    const role = p.role === 'admin' ? 'admin gedung' : `penonton${p.can_download ? ', boleh unduh' : ''}`;
    const text = element('div', 'min-w-0 flex-1');
    text.append(element('p', 'truncate', `${p.name} (${p.email})`), element('p', 'text-xs text-zinc-500', `${target} · ${role}`));
    item.append(text);
    if (p.role !== 'admin' || me.is_super_admin) {
      const scope = p.camera_id ? `camera_id=${p.camera_id}` : `workspace_id=${p.workspace_id}`;
      item.append(act('Cabut', () => save(`/api/permissions?user_id=${p.user_id}&${scope}`, 'DELETE'), `Cabut izin ${p.email}?`));
    }
    return item;
  });
  if (!items.length) items.push(element('li', 'py-2 text-zinc-400', 'Belum ada izin.'));
  $('permissions').replaceChildren(...items);
  $('add-permission').onclick = () => permissionDialog(workspaces, cameras);
  $('add-permission').disabled = !workspaces.length;
}

// ---- user ----

function userFields(user) {
  return [
    { name: 'name', label: 'Nama', value: user?.name, required: true },
    { name: 'email', label: 'Email', type: 'email', value: user?.email, required: true },
  ];
}

const passwordField = { name: 'password', label: 'Kata sandi (minimal 12 karakter)', type: 'password', required: true };

function addUser() {
  formDialog('User baru', [...userFields(), passwordField, { name: 'is_super_admin', label: 'Super Admin', type: 'checkbox' }],
    (values) => save('/api/users', 'POST', values));
}

async function userDevices(user) {
  const dialog = element('dialog', 'm-auto w-[min(32rem,92vw)] rounded-lg border border-zinc-700 bg-zinc-900 p-4 text-zinc-100 backdrop:bg-black/70');
  const error = element('p', 'text-red-400');
  const list = await deviceList(`/api/users/${user.id}/devices`, (err) => { error.textContent = err.message; });
  dialog.append(element('h2', 'font-semibold', `Perangkat ${user.name}`), list, error, button('Tutup', () => dialog.close(), 'mt-2'));
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
}

function renderUsers(users) {
  $('users-section').hidden = !me.is_super_admin;
  const items = users.map((user) => {
    const url = `/api/users/${user.id}`;
    const self = user.email === me.email;
    const item = element('li', 'flex flex-wrap items-center gap-2 py-2');
    const marks = [user.is_super_admin && 'Super Admin', user.disabled && 'nonaktif', self && 'Anda'].filter(Boolean);
    const text = element('div', 'min-w-0 flex-1');
    text.append(element('p', 'truncate', `${user.name} (${user.email})`), element('p', 'text-xs text-zinc-500', marks.join(' · ')));
    item.append(
      text,
      button('Ubah', () => formDialog('Ubah user', userFields(user), (v) => save(url, 'PATCH', v))),
      button('Kata sandi', () => formDialog(`Kata sandi ${user.name}`, [passwordField], (v) => save(url, 'PATCH', v))),
      act('Perangkat', () => userDevices(user)),
    );
    if (!self) {
      item.append(
        act(user.is_super_admin ? 'Cabut Super Admin' : 'Jadikan Super Admin', () => save(url, 'PATCH', { is_super_admin: !user.is_super_admin }),
          `Ubah peran ${user.email}?`),
        act(user.disabled ? 'Aktifkan' : 'Nonaktifkan', () => save(url, 'PATCH', { disabled: !user.disabled })),
        act('Hapus', () => save(url, 'DELETE'), `Hapus user ${user.email}? Izin dan perangkatnya ikut terhapus.`),
      );
    }
    return item;
  });
  $('users').replaceChildren(...items);
}

$('add-building').addEventListener('click', addBuilding);
$('add-user').addEventListener('click', addUser);
