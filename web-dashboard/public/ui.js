// Dipakai semua halaman: panggilan API, pembuat elemen, dan dialog form.
import { cameraStatus } from './status.js';

export const $ = (id) => document.getElementById(id);

export class Unauthorized extends Error {}

let onUnauthorized = () => {};
export function handleUnauthorized(fn) {
  onUnauthorized = fn;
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
  invalid_code: 'Kode kamera hanya huruf kecil, angka, dan tanda hubung.',
  invalid_rtsp_url: 'URL kamera harus diawali rtsp:// dan tanpa spasi.',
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
  if (res?.status === 401) {
    onUnauthorized();
    throw new Unauthorized();
  }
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
  const b = element('button', `rounded border border-zinc-700 px-2 py-1 hover:bg-zinc-800 ${className}`, label);
  b.type = 'button';
  b.addEventListener('click', onClick);
  return b;
}

const TONES = { good: 'bg-green-500', bad: 'bg-red-500', off: 'bg-zinc-600' };

// Titik warna selalu ditemani teks, agar status terbaca tanpa membedakan warna.
export function statusBadge(camera, node) {
  const { text, tone } = cameraStatus(camera, node);
  const badge = element('span', 'inline-flex items-center gap-1.5 text-xs text-zinc-400');
  badge.append(element('span', `size-2 rounded-full ${TONES[tone]}`), text);
  return badge;
}

const inputClass = 'mt-1 w-full rounded border border-zinc-700 bg-night px-2 py-2';

// formDialog menampilkan form; dialog baru tertutup bila submit berhasil.
// fields: [{name, label, type, value, options, required, hint}]
export function formDialog(title, fields, submit, { onInput, action = 'Simpan' } = {}) {
  const dialog = element('dialog', 'm-auto w-[min(28rem,92vw)] rounded-lg border border-zinc-700 bg-zinc-900 p-4 text-zinc-100 backdrop:bg-black/70');
  const form = element('form', 'space-y-3');
  form.append(element('h2', 'text-base font-semibold', title));
  for (const field of fields) {
    const label = element('label', field.type === 'checkbox' ? 'flex items-center gap-2' : 'block');
    let input;
    if (field.options) {
      input = element('select', inputClass);
      for (const [value, text] of field.options) input.append(new Option(text, value));
    } else {
      input = element('input', field.type === 'checkbox' ? 'size-4' : inputClass);
      input.type = field.type ?? 'text';
    }
    input.name = field.name;
    if (field.type === 'checkbox') input.checked = !!field.value;
    else if (field.value !== undefined) input.value = field.value;
    input.required = !!field.required;
    if (field.step) input.step = field.step;
    input.autocomplete = field.type === 'password' ? 'new-password' : 'off';
    if (field.type === 'checkbox') label.append(input, field.label);
    else label.append(field.label, input);
    if (field.hint) label.append(element('span', 'mt-1 block text-xs text-zinc-500', field.hint));
    form.append(label);
  }
  const error = element('p', 'text-red-400');
  error.setAttribute('role', 'alert');
  const save = element('button', 'rounded bg-accent px-3 py-1.5 font-medium text-night', action);
  const row = element('div', 'flex justify-end gap-2');
  row.append(button('Batal', () => dialog.close()), save);
  form.append(error, row);
  if (onInput) form.addEventListener('input', (e) => onInput(form, e.target.name));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const values = {};
    for (const field of fields) {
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
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
}

// showSecret menampilkan sesuatu yang hanya bisa dilihat sekali.
export function showSecret(title, value, hint) {
  const dialog = element('dialog', 'm-auto w-[min(32rem,92vw)] rounded-lg border border-accent bg-zinc-900 p-4 text-zinc-100 backdrop:bg-black/70');
  const input = element('input', `${inputClass} font-mono text-xs`);
  input.readOnly = true;
  input.value = value;
  input.setAttribute('aria-label', title);
  input.addEventListener('focus', () => input.select());
  const close = button('Sudah saya salin', () => dialog.close(), 'mt-3');
  dialog.append(element('h2', 'text-base font-semibold', title), element('p', 'mt-1 text-zinc-400', hint), input, close);
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
}
