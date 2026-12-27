import test from 'node:test';
import assert from 'node:assert/strict';
import { SIZES, grid, pageCount, clampPage, pageItems, pageAfterResize, pageOf, smaller, sources, IDLE_CHOICES, idleMinutes, isIdle } from './public/layout.js';

test('susunan 1 sampai 16, mendatar dan tegak', () => {
  assert.deepEqual(SIZES, [1, 2, 4, 6, 9, 12, 16]);
  const shape = (portrait) => SIZES.map((n) => { const g = grid(n, portrait); return `${g.cols}x${g.rows}`; });
  assert.deepEqual(shape(false), ['1x1', '2x1', '2x2', '3x2', '3x3', '4x3', '4x4']);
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
