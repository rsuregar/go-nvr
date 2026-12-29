// Dipakai semua halaman: panggilan API, pembuat elemen, dan dialog form.
import { cameraStatus } from './status.js';

export const $ = (id) => document.getElementById(id);

export class Unauthorized extends Error {}

let onUnauthorized = () => {};
export function handleUnauthorized(fn) {
  onUnauthorized = fn;
}
// Dipakai pemanggil fetch sendiri saat server menjawab 401.
export function sessionExpired() {
  onUnauthorized();
  return new Unauthorized();
}

const MESSAGES = {
  invalid_name: 'Nama wajib diisi dan tidak terlalu panjang.',
  invalid_email: 'Alamat email tidak sah.',
  invalid_password: 'Kata sandi harus 12 sampai 72 karakter.',
  email_taken: 'Email itu sudah dipakai.',
  not_yourself: 'Tidak bisa dilakukan pada akun Anda sendiri.',
  invalid_slug: 'Slug hanya huruf kecil, angka, dan tanda hubung.',
  invalid_ip: 'IP tidak sah. Contoh: 10.10.0.11.',
  ip_taken: 'IP itu sudah dipakai gedung lain.',
  invalid_timezone: 'Zona waktu tidak dikenal. Contoh: Asia/Jakarta.',
  slug_taken: 'Slug itu sudah dipakai.',
  has_cameras: 'Gedung masih punya kamera. Hapus kameranya dulu.',
  invalid_camera: 'Salah satu kamera sudah tidak ada. Muat ulang halaman.',
  name_taken: 'Nama kelompok itu sudah dipakai.',
  invalid_code: 'Kode kamera hanya huruf kecil, angka, dan tanda hubung.',
  invalid_rtsp_url: 'URL kamera harus diawali rtsp:// dan tanpa spasi.',
  invalid_subnet: 'Subnet harus IPv4 privat /24 sampai /32. Contoh: 192.168.10.0/24.',
  invalid_host: 'IP perangkat harus IPv4 privat. Contoh: 192.168.10.2.',
  invalid_port: 'Port HTTP harus 1 sampai 65535 (umumnya 80).',
  invalid_credentials: 'Username dan password perangkat wajib diisi.',
  scan_busy: 'Pemindaian sedang berjalan. Tunggu beberapa detik lalu coba lagi.',
  code_taken: 'Kode kamera itu sudah dipakai di gedung ini.',
  user_not_found: 'Tidak ada user aktif dengan email itu.',
  invalid_pair_code: 'Kode tidak cocok atau sudah kedaluwarsa. Lihat kode yang sedang tampil di TV.',
  too_many_attempts: 'Terlalu banyak percobaan. Coba lagi 10 menit lagi.',
  forbidden: 'Anda tidak berhak melakukan ini.',
  not_found: 'Data tidak ditemukan. Muat ulang halaman.',
};

export async function api(path, { body, ...options } = {}) {
  if (body !== undefined) {
    options.body = JSON.stringify(body);
    options.headers = { 'Content-Type': 'application/json' };
  }
  const res = await fetch(path, { credentials: 'same-origin', ...options }).catch(() => null);
  if (res?.status === 401) throw sessionExpired();
  const data = res && res.status !== 204 ? await res.json().catch(() => null) : null;
  if (!res?.ok) throw new Error(MESSAGES[data?.error] ?? 'Server tidak bisa dihubungi. Coba lagi.');
  return data;
}

export function element(tag, className, text) {
  const el = document.createElement(tag);
  el.className = className;
  if (text !== undefined) el.textContent = text;
  return el;
}

export function button(label, onClick, className = '') {
  const b = element('button', `btn ${className}`, label);
  b.type = 'button';
  b.addEventListener('click', onClick);
  return b;
}

const TONES = { good: 'bg-good', bad: 'bg-bad', off: 'bg-muted' };
export const dot = (tone, className = '') => element('span', `size-[7px] shrink-0 rounded-full ${TONES[tone]} ${className}`);

// Titik warna selalu ditemani teks, agar status terbaca tanpa membedakan warna.
export function statusBadge(camera, node) {
  const { text, tone } = cameraStatus(camera, node);
  const badge = element('span', 'inline-flex items-center gap-1.5 text-xs text-soft');
  badge.append(dot(tone), text);
  return badge;
}

function openDialog(dialog) {
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
}

export function showDialog(title, ...content) {
  const dialog = element('dialog', 'dialog');
  const close = button('Tutup', () => dialog.close(), 'mt-4');
  dialog.append(element('h2', 'mb-2 text-[19px] font-bold', title), ...content, close);
  openDialog(dialog);
  return dialog;
}

// checkList: banyak pilihan, dikelompokkan, dengan saringan. Dipakai memilih kamera dari semua gedung.
function checkList({ name, label, sections, value = [], hidden = false }) {
  const box = element('fieldset', 'mt-1 flex flex-col gap-1.5');
  box.hidden = hidden;
  box.append(element('legend', 'mb-1.5 font-semibold', label));
  const search = element('input', 'field h-9 rounded-lg');
  search.type = 'search';
  search.placeholder = 'Saring, misalnya parkir';
  search.setAttribute('aria-label', `Saring ${label}`);
  search.addEventListener('keydown', (e) => e.key === 'Enter' && e.preventDefault()); // Enter tidak menyimpan
  const list = element('div', 'flex max-h-[40dvh] flex-col overflow-auto rounded-lg bg-night p-2');
  const chosen = new Set(value);
  for (const [title, options] of sections) {
    const section = element('div', 'flex flex-col');
    section.append(element('p', 'px-1 py-1 text-xs text-muted', title));
    for (const [id, text] of options) {
      const row = element('label', 'flex min-h-8 items-center gap-2.5 px-1');
      const input = element('input', 'size-[18px] accent-accent');
      input.type = 'checkbox';
      input.name = name;
      input.value = id;
      input.checked = chosen.has(id);
      row.dataset.text = `${title} ${text}`.toLowerCase();
      row.append(input, text);
      section.append(row);
    }
    list.append(section);
  }
  search.addEventListener('input', () => {
    const query = search.value.trim().toLowerCase();
    for (const section of list.children) {
      for (const row of section.querySelectorAll('label')) row.hidden = !row.dataset.text.includes(query);
      section.hidden = ![...section.querySelectorAll('label')].some((row) => !row.hidden);
    }
  });
  box.append(search, list);
  return box;
}

// formDialog menampilkan form; dialog baru tertutup bila submit berhasil.
// fields: [{name, label, type, value, options, required, hint, step, advanced}]
// type 'checks': {sections: [[judul, [[nomor, teks]]]], value: [nomor], hidden} menghasilkan daftar nomor.
// advanced: disimpan di bagian "Pengaturan lanjutan" yang tertutup saat membuat baru.
export function formDialog(title, fields, submit, { onInput, action = 'Simpan', note, openAdvanced = false } = {}) {
  const dialog = element('dialog', 'dialog');
  const form = element('form', 'flex flex-col gap-3 text-sm');
  form.append(element('h2', 'text-[19px] font-bold', title));
  const advanced = element('details', 'flex flex-col');
  advanced.open = openAdvanced;
  advanced.append(element('summary', 'py-1 text-muted', 'Pengaturan lanjutan'));
  for (const field of fields) {
    if (field.type === 'checks') {
      form.append(checkList(field));
      continue;
    }
    const checkbox = field.type === 'checkbox';
    const label = element('label', checkbox ? 'flex min-h-8 items-center gap-2.5' : 'mt-1 flex flex-col gap-1.5 font-semibold');
    let input;
    if (field.options) {
      input = element('select', 'field');
      for (const [value, text] of field.options) input.append(new Option(text, value));
    } else {
      input = element('input', checkbox ? 'size-[18px] accent-accent' : 'field');
      input.type = field.type ?? 'text';
    }
    input.name = field.name;
    if (checkbox) input.checked = !!field.value;
    else if (field.value !== undefined) input.value = field.value;
    input.required = !!field.required;
    if (field.step) input.step = field.step;
    input.autocomplete = field.type === 'password' ? 'new-password' : 'off';
    if (checkbox) label.append(input, field.label);
    else label.append(field.label, input);
    if (field.hint) label.append(element('span', 'text-xs font-normal text-muted', field.hint));
    (field.advanced ? advanced : form).append(label);
  }
  if (advanced.children.length > 1) form.append(advanced);
  if (note) form.append(element('p', 'text-soft', note));
  const error = element('p', 'text-bad empty:hidden');
  error.setAttribute('role', 'alert');
  const save = element('button', 'btn-primary h-[42px] px-5', action);
  const row = element('div', 'mt-1 flex justify-end gap-2.5');
  row.append(button('Batal', () => dialog.close(), 'h-[42px] rounded-[11px] px-4'), save);
  form.append(error, row);
  if (onInput) form.addEventListener('input', (e) => onInput(form, e.target.name));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const values = {};
    for (const field of fields) {
      if (field.type === 'checks') {
        values[field.name] = [...form.querySelectorAll(`input[name="${field.name}"]:checked`)].map((i) => Number(i.value));
        continue;
      }
      // namedItem: elements['length'] adalah jumlah kolom, bukan kolom bernama length.
      const input = form.elements.namedItem(field.name);
      values[field.name] = field.type === 'checkbox' ? input.checked : input.value;
    }
    save.disabled = true;
    error.textContent = '';
    try {
      await submit(values);
      dialog.close();
    } catch (err) {
      if (err instanceof Unauthorized) dialog.close();
      else error.textContent = err.message;
    } finally {
      save.disabled = false;
    }
  });
  dialog.append(form);
  openDialog(dialog);
}

// showSecret menampilkan sesuatu yang hanya bisa dilihat sekali.
export function showSecret(title, value, hint) {
  const dialog = element('dialog', 'dialog border-accent');
  const input = element('input', 'field my-3 h-auto py-3 font-mono text-xs');
  input.readOnly = true;
  input.value = value;
  input.setAttribute('aria-label', title);
  input.addEventListener('focus', () => input.select());
  dialog.append(element('h2', 'text-[19px] font-bold', title), element('p', 'mt-1 text-soft', hint), input,
    button('Sudah saya salin', () => dialog.close()));
  openDialog(dialog);
}
