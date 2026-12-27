import { $, api, element, button } from './ui.js';

const KINDS = { web: 'Web', mobile: 'HP', tv: 'TV' };
const when = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' });

// deviceList dipakai halaman Perangkat dan dialog Super Admin di Kelola.
export async function deviceList(base, report) {
  const devices = await api(base);
  const list = element('ul', 'divide-y divide-zinc-800');
  for (const device of devices) {
    const item = element('li', 'flex flex-wrap items-center gap-2 py-2');
    const text = element('div', 'min-w-0 flex-1');
    text.append(
      element('p', '', `${KINDS[device.kind] ?? device.kind}${device.current ? ' (perangkat ini)' : ''}`),
      element('p', 'truncate text-xs text-zinc-500', `${device.device_name || 'tanpa nama'} · terakhir ${when.format(new Date(device.last_used_at))}`),
    );
    item.append(text);
    if (!device.current) {
      item.append(button('Cabut', async () => {
        try {
          await api(`${base}/${device.id}`, { method: 'DELETE' });
          item.remove();
        } catch (err) {
          report(err);
        }
      }));
    }
    list.append(item);
  }
  if (!devices.length) list.append(element('li', 'py-2 text-zinc-400', 'Tidak ada perangkat yang sedang masuk.'));
  return list;
}

$('pair-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const form = e.target;
  const message = $('pair-message');
  message.textContent = '';
  try {
    await api('/api/auth/device/approve', { method: 'POST', body: { user_code: form.elements.namedItem('code').value } });
    form.reset();
    message.className = 'text-green-400';
    message.textContent = 'TV disetujui. Beberapa detik lagi TV masuk sendiri.';
    setTimeout(loadDevices, 8000); // TV mengambil sesinya paling lama 5 detik lagi
  } catch (err) {
    message.className = 'text-red-400';
    message.textContent = err.message;
  }
});

export async function loadDevices() {
  const report = (err) => { $('devices-error').textContent = err.message; };
  $('devices-error').textContent = '';
  try {
    $('devices-list').replaceChildren(await deviceList('/api/me/devices', report));
  } catch (err) {
    report(err);
  }
}
