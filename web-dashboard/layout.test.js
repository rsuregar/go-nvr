import test from 'node:test';
import assert from 'node:assert/strict';
import { SIZES, grid, pageCount, clampPage, pageItems, pageAfterResize, pageOf, smaller, sources, savedSize, IDLE_CHOICES, idleMinutes, isIdle, failureText, inScope, scopeChoices, tileKey } from './public/layout.js';

test('susunan 1 sampai 16, mendatar dan tegak', () => {
  assert.deepEqual(SIZES, [1, 2, 4, 6, 9, 12, 16]);
  const shape = (portrait) => SIZES.map((n) => { const g = grid(n, portrait); return `${g.cols}x${g.rows}`; });
  assert.deepEqual(shape(false), ['1x1', '2x1', '2x2', '3x3', '3x3', '4x3', '4x4']);
  // 6 mendatar: satu kamera besar (2x2) dan lima kecil.
  assert.deepEqual(SIZES.filter((n) => grid(n, false).big), [6]);
  assert.deepEqual(SIZES.filter((n) => grid(n, true).big), []);
  assert.deepEqual(shape(true), ['1x1', '1x2', '2x2', '2x3', '3x3', '3x4', '4x4']);
});

test('halaman', () => {
  const list = [1, 2, 3, 4, 5, 6, 7, 8, 9];
  assert.equal(pageCount(9, 4), 3);
  assert.equal(pageCount(0, 4), 1);
  assert.deepEqual(pageItems(list, 2, 4), [9]);
  assert.equal(clampPage(5, 9, 4), 2);
  assert.equal(clampPage(-1, 9, 4), 0);
  assert.equal(clampPage(1, 0, 4), 0);
  assert.equal(pageOf(8, 4), 2);
});

test('ganti susunan: kamera pertama yang tampak tetap tampak', () => {
  for (const from of SIZES) {
    for (const to of SIZES) {
      for (let page = 0; page < pageCount(20, from); page++) {
        const first = page * from;
        const items = pageItems([...Array(20).keys()], pageAfterResize(page, from, to), to);
        assert.ok(items.includes(first), `${from} hlm ${page} -> ${to}: ${first} tidak tampak`);
      }
    }
  }
});

test('susunan lebih kecil untuk saran saat gagal', () => {
  assert.equal(smaller(16), 12);
  assert.equal(smaller(2), 1);
  assert.equal(smaller(1), null);
});

test('urutan sumber: WebRTC, HLS, lalu versi H.264', () => {
  assert.deepEqual(sources('gedung-1', 'gerbang'), [
    { kind: 'webrtc', url: '/webrtc/gedung-1/gerbang/whep' },
    { kind: 'hls', url: '/live/gedung-1/gerbang/index.m3u8' },
    { kind: 'webrtc', url: '/webrtc/gedung-1/gerbang_h264/whep' },
    { kind: 'hls', url: '/live/gedung-1/gerbang_h264/index.m3u8' },
  ]);
});

test('pilihan waktu idle: bawaan 5 menit, bisa nyala terus', () => {
  assert.deepEqual(IDLE_CHOICES.map(([minutes]) => minutes), [5, 10, 30, 60, 0]);
  assert.equal(idleMinutes(null), 5);
  assert.equal(idleMinutes('abc'), 5);
  assert.equal(idleMinutes('7'), 5);
  assert.equal(idleMinutes('10'), 10);
  assert.equal(idleMinutes('0'), 0);
  const minute = 60_000;
  assert.equal(isIdle(0, 5 * minute, 5), false);
  assert.equal(isIdle(0, 5 * minute + 1, 5), true);
  assert.equal(isIdle(0, 1000 * minute, 0), false);
});

test('pesan gagal tidak menyalahkan browser; petunjuk mengikuti keadaan kamera', () => {
  assert.equal(failureText({ recording: true, sub_codec: 'hevc' }, false), 'Kamera tidak bisa ditampilkan. Dicoba lagi otomatis.');
  assert.equal(failureText({ sub_codec: 'h264' }, false), 'Kamera tidak merekam: periksa kamera atau STB gedung. Dicoba lagi otomatis.');
  // Susunan yang lebih kecil tidak menolong kamera yang memang tidak merekam.
  assert.doesNotMatch(failureText({ recording: false }, true), /susunan/);
  assert.match(failureText({ recording: true }, true), /susunan yang lebih kecil/);
});

const cameras = [
  { id: 1, workspace: { id: 7, name: 'SD' } }, { id: 2, workspace: { id: 8, name: 'TK' } }, { id: 3, workspace: { id: 7, name: 'SD' } },
];
const groups = [{ id: 5, name: 'Parkir', camera_ids: [3, 2] }, { id: 6, name: 'Kosong', camera_ids: [] }];

test('Pantau bisa dibatasi ke satu gedung atau satu kelompok', () => {
  const ids = (scope) => inScope(cameras, groups, scope).map((c) => c.id);
  assert.deepEqual(ids('w:7'), [1, 3]);
  assert.deepEqual(ids('g:5'), [2, 3], 'kelompok lintas gedung, urutan daftar kamera');
  assert.deepEqual(ids(''), [1, 2, 3]);
  assert.deepEqual(ids('w:99'), [1, 2, 3], 'gedung yang hilang berarti semua');
  assert.deepEqual(ids('g:6'), [1, 2, 3], 'kelompok tanpa kamera berarti semua');
  assert.deepEqual(ids('g:99'), [1, 2, 3], 'kelompok yang hilang berarti semua');
});

test('pilihan cakupan: gedung lalu kelompok yang ada isinya', () => {
  assert.deepEqual(scopeChoices(cameras, groups), [['', 'Semua'], ['w:7', 'SD'], ['w:8', 'TK'], ['g:5', 'Parkir']]);
  assert.deepEqual(scopeChoices(cameras.slice(0, 1), []), [], 'satu gedung tanpa kelompok: tidak perlu pilihan');
  assert.deepEqual(scopeChoices(cameras.slice(0, 1), [{ id: 5, name: 'Parkir', camera_ids: [1] }]),
    [['', 'Semua'], ['w:7', 'SD'], ['g:5', 'Parkir']]);
});

test('susunan tersimpan yang tidak dikenal kembali ke bawaan halaman itu', () => {
  assert.equal(savedSize('9', 6), 9);
  assert.equal(savedSize(null, 6), 6);
  assert.equal(savedSize('7', 16), 16);
  assert.equal(savedSize('', 16), 16);
});

test('tileKey: kotak dibuat ulang bila nama atau hak unduh berubah, bukan bila status berubah', () => {
  const camera = { id: 1, code: 'gerbang', name: 'Gerbang', can_download: true, recording: true, workspace: { slug: 'g1', name: 'Gedung 1', timezone: 'Asia/Jakarta' } };
  const key = tileKey(camera);
  assert.equal(tileKey({ ...camera, recording: false, last_error: 'x' }), key);
  assert.notEqual(tileKey({ ...camera, name: 'Gerbang depan' }), key);
  assert.notEqual(tileKey({ ...camera, can_download: false }), key);
  assert.notEqual(tileKey({ ...camera, workspace: { ...camera.workspace, name: 'Gedung Satu' } }), key);
});
