import test from 'node:test';
import assert from 'node:assert/strict';
import { suggestGroups, suggestBuildings } from './public/presets.js';

const workspaces = [{ id: 1, name: 'SD' }, { id: 2, name: 'TK' }];
const cameras = [
  [{ id: 10, name: 'gerbang-depan' }, { id: 11, name: 'Parkiran Motor' }, { id: 12, name: 'Kelas1' }],
  [{ id: 20, name: 'Parkir' }, { id: 21, name: 'Lapangan' }, { id: 22, name: 'pintu kelas 2' }],
];
const byName = (list) => Object.fromEntries(list.map((g) => [g.name, g.camera_ids]));

test('contoh kelompok mencentang kamera dari semua gedung menurut namanya', () => {
  const got = byName(suggestGroups(workspaces, cameras, []));
  assert.deepEqual(got['Parkir'], [11, 20]);
  assert.deepEqual(got['Gerbang & pintu masuk'], [10]);
  assert.deepEqual(got['Ruang kelas'], [12, 22]);
  assert.deepEqual(got['Lapangan & halaman'], [21]);
});

test('contoh tanpa kamera yang cocok tetap ditawarkan', () => {
  assert.deepEqual(byName(suggestGroups(workspaces, cameras, []))['Fasilitas umum'], []);
});

test('nama yang sudah dipakai tidak ditawarkan lagi', () => {
  const names = suggestGroups(workspaces, cameras, [{ name: 'parkir ' }]).map((g) => g.name);
  assert.ok(!names.includes('Parkir'));
  assert.equal(names.length, 6);
});

test('empat gedung sekolah ditawarkan dengan nama dan slug siap isi', () => {
  assert.deepEqual(suggestBuildings([]), [
    { slug: 'smp-sma', name: 'SMP-SMA' },
    { slug: 'sd', name: 'SD' },
    { slug: 'sd-yayasan', name: 'SD-Yayasan' },
    { slug: 'tk', name: 'TK' },
  ]);
});

test('gedung yang slug atau namanya sudah ada tidak ditawarkan lagi', () => {
  const got = suggestBuildings([{ slug: 'sd', name: 'Gedung Dasar' }, { slug: 'gedung-tk', name: 'tk ' }]);
  assert.deepEqual(got.map((b) => b.slug), ['smp-sma', 'sd-yayasan']);
});
