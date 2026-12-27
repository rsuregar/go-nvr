import test from 'node:test';
import assert from 'node:assert/strict';
import { dayRange, layout, segmentAt, nextSegment, hourWindow } from './public/timeline.js';

const seg = (iso, seconds) => ({ started_at: iso, duration_ms: seconds * 1000 });
const at = (iso) => Date.parse(iso);

test('dayRange memakai zona waktu gedung', () => {
  const { from, to } = dayRange('2026-12-27', 'Asia/Jakarta');
  assert.equal(from.toISOString(), '2026-12-26T17:00:00.000Z');
  assert.equal(to - from, 24 * 3600e3);
});

test('dayRange pada hari pergantian jam musim panas', () => {
  const short = dayRange('2026-03-29', 'Europe/Berlin');
  const long = dayRange('2026-10-25', 'Europe/Berlin');
  assert.equal(short.from.toISOString(), '2026-03-28T23:00:00.000Z');
  assert.equal(short.to - short.from, 23 * 3600e3);
  assert.equal(long.to - long.from, 25 * 3600e3);
});

test('layout memotong segmen di batas hari', () => {
  const { from, to } = dayRange('2026-12-28', 'Asia/Jakarta');
  const [first] = layout([seg('2026-12-27T16:58:00Z', 300)], +from, +to);
  assert.equal(first.index, 0);
  assert.equal(first.leftPct, 0);
  assert.ok(Math.abs(first.widthPct - (3 / 1440) * 100) < 1e-9);
});

test('layout meneruskan tanda jam tidak pasti', () => {
  const { from, to } = dayRange('2026-12-28', 'Asia/Jakarta');
  const bars = layout([
    { ...seg('2026-12-27T18:00:00Z', 60), time_uncertain: true },
    seg('2026-12-27T19:00:00Z', 60),
  ], +from, +to);
  assert.deepEqual(bars.map((b) => b.uncertain), [true, false]);
});

test('layout membuang segmen di luar hari', () => {
  assert.deepEqual(layout([seg('2026-12-20T00:00:00Z', 300)], at('2026-12-27T00:00:00Z'), at('2026-12-28T00:00:00Z')), []);
});

const list = [seg('2026-12-27T01:00:00Z', 300), seg('2026-12-27T02:00:00Z', 300)];

test('segmentAt', () => {
  assert.deepEqual(segmentAt(list, at('2026-12-27T01:00:00Z')), { index: 0, offsetSec: 0 });
  assert.deepEqual(segmentAt(list, at('2026-12-27T02:01:30Z')), { index: 1, offsetSec: 90 });
  assert.equal(segmentAt(list, at('2026-12-27T01:05:00Z')), null);
  assert.equal(segmentAt(list, at('2026-12-27T00:00:00Z')), null);
});

test('nextSegment', () => {
  assert.equal(nextSegment(list, at('2026-12-27T00:00:00Z')), 0);
  assert.equal(nextSegment(list, at('2026-12-27T01:30:00Z')), 1);
  assert.equal(nextSegment(list, at('2026-12-27T02:00:00Z')), null);
});

test('garis waktu Pantau: enam jam, berakhir di jam penuh berikutnya', () => {
  const at = Date.parse('2026-12-27T04:14:22Z');
  assert.deepEqual(hourWindow(at, 6), { from: Date.parse('2026-12-26T23:00:00Z'), to: Date.parse('2026-12-27T05:00:00Z') });
  // Tepat di jam penuh: jam itu belum habis dipakai.
  const sharp = Date.parse('2026-12-27T04:00:00Z');
  assert.equal(hourWindow(sharp, 6).to, Date.parse('2026-12-27T05:00:00Z'));
});
