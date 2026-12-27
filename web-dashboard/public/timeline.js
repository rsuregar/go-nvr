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
