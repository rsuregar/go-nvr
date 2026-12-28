import test from 'node:test';
import assert from 'node:assert/strict';
import { monthGrid, shiftMonth, dayState } from './public/calendar.js';

test('monthGrid mulai Senin dan memberi kotak kosong di depan', () => {
  const grid = monthGrid('2026-12'); // 1 Des 2026 hari Selasa
  assert.deepEqual(grid.slice(0, 3), [null, '2026-12-01', '2026-12-02']);
  assert.equal(grid.at(-1), '2026-12-31');
  assert.equal(monthGrid('2026-11').indexOf('2026-11-01'), 6); // Minggu
  assert.equal(monthGrid('2028-02').at(-1), '2028-02-29');
});

test('shiftMonth menyeberang tahun', () => {
  assert.equal(shiftMonth('2026-12', 1), '2027-01');
  assert.equal(shiftMonth('2027-01', -1), '2026-12');
});

test('dayState membedakan hari berrekaman, kosong, dan belum tiba', () => {
  const days = new Set(['2026-12-27']);
  assert.equal(dayState('2026-12-27', days, '2026-12-28'), 'recorded');
  assert.equal(dayState('2026-12-26', days, '2026-12-28'), 'empty');
  assert.equal(dayState('2026-12-29', days, '2026-12-28'), 'future');
  assert.equal(dayState('2026-12-26', null, '2026-12-28'), 'unknown'); // daftar gagal dimuat
});
