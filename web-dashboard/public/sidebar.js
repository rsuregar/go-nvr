// Pohon kamera di kiri: per gedung, bisa dicari.
import { $, element, dot } from './ui.js';
import { cameraStatus } from './status.js';

let workspaces = [];
let lists = [];
let selected = null;
let onPick = () => {};
const toggled = new Set(); // gedung yang keadaan buka-tutupnya diubah pengguna

export const handlePick = (fn) => { onPick = fn; };

export function renderTree(nextWorkspaces, nextLists) {
  workspaces = nextWorkspaces;
  lists = nextLists;
  draw();
}

export function markSelected(id) {
  selected = id;
  for (const b of $('tree').querySelectorAll('[data-camera]')) {
    if (Number(b.dataset.camera) === id) b.setAttribute('aria-current', 'page');
    else b.removeAttribute('aria-current');
  }
}

function draw() {
  const query = $('tree-search').value.trim().toLowerCase();
  const total = lists.flat().filter((c) => c.is_active);
  const rec = total.filter((c) => c.recording).length;
  const live = total.filter((c) => c.live).length;
  const ready = total.filter((c) => c.live || c.direct_live).length;
  $('tree-count').textContent = !total.length ? ''
    : rec > 0 ? `${rec}/${total.length} merekam`
    : live > 0 ? `${live}/${total.length} live`
    : ready > 0 ? `${ready}/${total.length} siap`
    : `0/${total.length} aktif`;
  // Kamera sedikit: semua gedung terbuka. Banyak: hanya yang pertama.
  const openByDefault = (i) => total.length <= 30 || i === 0;

  const groups = workspaces.flatMap((workspace, i) => {
    const matches = lists[i].filter((c) => !query || `${workspace.name} ${c.name}`.toLowerCase().includes(query));
    if (query && !matches.length) return [];
    const open = query ? true : openByDefault(i) !== toggled.has(workspace.id);
    const group = element('div', '');
    const head = element('button', 'flex h-10 w-full items-center gap-2 rounded-lg px-1.5 text-left font-semibold');
    head.type = 'button';
    head.setAttribute('aria-expanded', String(open));
    head.append(element('span', 'flex-1 truncate', workspace.name), element('span', 'text-muted', open ? '–' : '+'));
    head.addEventListener('click', () => {
      if (!toggled.delete(workspace.id)) toggled.add(workspace.id);
      draw();
    });
    group.append(head);
    for (const camera of open ? matches : []) {
      const { text, tone } = cameraStatus(camera, workspace.node);
      const row = element('button', 'flex h-[34px] w-full items-center gap-2 rounded-lg pr-1.5 pl-3 text-left text-soft hover:bg-raised aria-[current=page]:bg-raised aria-[current=page]:text-white');
      row.type = 'button';
      row.dataset.camera = camera.id;
      if (selected === camera.id) row.setAttribute('aria-current', 'page');
      row.title = text;
      row.append(element('span', 'flex-1 truncate', camera.name),
        element('span', tone === 'good' ? 'sr-only' : `text-[11px] ${tone === 'bad' ? 'text-bad' : 'text-muted'}`, text), dot(tone));
      row.addEventListener('click', () => onPick(camera, workspace));
      group.append(row);
    }
    return [group];
  });
  if (!groups.length) groups.push(element('p', 'text-muted', query ? 'Tidak ada kamera yang cocok.' : 'Belum ada kamera yang bisa Anda lihat.'));
  $('tree').replaceChildren(...groups);
}

$('tree-search').addEventListener('input', draw);
