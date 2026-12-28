// Perhitungan garis waktu, tanpa DOM supaya bisa dites.

// Selisih zona waktu terhadap UTC (ms) pada saat tertentu.
function offsetAt(ms, timeZone) {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat('en-US', {
      timeZone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', second: '2-digit',
    }).formatToParts(ms).map((p) => [p.type, p.value]),
  );
  const wall = Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second);
  return wall - Math.floor(ms / 1000) * 1000;
}

// Saat ketika jam dinding di zona itu menunjukkan tanggal dan detik sejak tengah malam ini.
export function instant(year, month, day, seconds, timeZone) {
  const wall = Date.UTC(year, month - 1, day, 0, 0, seconds);
  const first = wall - offsetAt(wall, timeZone);
  return new Date(wall - offsetAt(first, timeZone)); // koreksi kedua untuk hari pergantian jam
}

export function dayRange(dateStr, timeZone) {
  const [y, m, d] = dateStr.split('-').map(Number);
  return { from: instant(y, m, d, 0, timeZone), to: instant(y, m, d + 1, 0, timeZone) };
}

const startOf = (s) => Date.parse(s.started_at);
const endOf = (s) => startOf(s) + s.duration_ms;

export function layout(segments, fromMs, toMs) {
  const span = toMs - fromMs;
  return segments.flatMap((s, index) => {
    const a = Math.max(startOf(s), fromMs);
    const b = Math.min(endOf(s), toMs);
    const uncertain = !!s.time_uncertain;
    return b > a ? [{ index, uncertain, leftPct: ((a - fromMs) / span) * 100, widthPct: ((b - a) / span) * 100 }] : [];
  });
}

export function segmentAt(segments, tMs) {
  const index = segments.findIndex((s) => tMs >= startOf(s) && tMs < endOf(s));
  return index < 0 ? null : { index, offsetSec: (tMs - startOf(segments[index])) / 1000 };
}

export function nextSegment(segments, tMs) {
  const index = segments.findIndex((s) => startOf(s) > tMs);
  return index < 0 ? null : index;
}

// Jendela garis waktu Pantau: sekian jam, berakhir di jam penuh berikutnya.
export function hourWindow(nowMs, hours) {
  const hour = 3_600_000;
  const to = (Math.floor(nowMs / hour) + 1) * hour;
  return { from: to - hours * hour, to };
}

const GAP_MIN = 60e3;
const UPLOAD_GRACE = 15 * 60e3;

// Bagian satu hari tanpa rekaman. Segmen hari ini baru terunggah beberapa menit sesudah selesai,
// jadi ujung yang baru lewat tidak dituduh putus. Hari tanpa rekaman sama sekali tidak dirinci.
export function gaps(segments, fromMs, toMs, nowMs) {
  if (!segments.length) return [];
  const lastEnd = Math.max(...segments.map(endOf));
  const end = Math.min(toMs, nowMs, Math.max(lastEnd, nowMs - UPLOAD_GRACE));
  const found = [];
  let covered = fromMs;
  for (const s of segments) {
    const start = Math.min(startOf(s), end);
    if (start - covered >= GAP_MIN) found.push({ from: covered, to: start });
    covered = Math.max(covered, endOf(s));
  }
  if (end - covered >= GAP_MIN) found.push({ from: covered, to: end });
  return found;
}

export function gapText(list, timeZone, dayEnd) {
  if (!list.length) return '';
  const time = new Intl.DateTimeFormat('id-ID', { timeZone, hour: '2-digit', minute: '2-digit' });
  const show = (ms) => (ms === dayEnd ? '24.00' : time.format(ms));
  const parts = list.slice(0, 3).map((g) => `${show(g.from)}–${show(g.to)}`);
  if (list.length > 3) parts.push(`dan ${list.length - 3} lagi`);
  return `Terputus: ${parts.join(', ')}`;
}
