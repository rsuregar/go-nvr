import test from 'node:test';
import assert from 'node:assert/strict';
import { wallTime, timeOfDay, clipURL, clipName, clipNotice, clipFailure } from './public/clip.js';

test('jam dinding gedung menjadi RFC3339', () => {
  assert.equal(wallTime('2026-12-27', '08:30:15', 'Asia/Jakarta').toISOString(), '2026-12-27T01:30:15.000Z');
  assert.equal(wallTime('2026-12-27', '08:30', 'Asia/Jayapura').toISOString(), '2026-12-26T23:30:00.000Z');
  // Hari pergantian jam: 12.00 tetap 12.00.
  assert.equal(wallTime('2026-03-29', '12:00:00', 'Europe/Berlin').toISOString(), '2026-03-29T10:00:00.000Z');
});

test('posisi putar mengisi kolom jam', () => {
  assert.equal(timeOfDay(Date.parse('2026-12-27T01:30:15Z'), 'Asia/Jakarta'), '08:30:15');
  assert.equal(timeOfDay(Date.parse('2026-12-26T17:00:00Z'), 'Asia/Jakarta'), '00:00:00');
});

test('alamat dan nama file klip', () => {
  assert.equal(clipURL(7, new Date('2026-12-27T01:30:00Z'), '60'), '/api/cameras/7/clip?start=2026-12-27T01%3A30%3A00.000Z&duration=60');
  assert.equal(clipName('attachment; filename="gerbang-20261227-083000-klip.mp4"'), 'gerbang-20261227-083000-klip.mp4');
  assert.equal(clipName(null), 'klip.mp4');
});

test('bagian kosong dan galat diberitahukan', () => {
  assert.equal(clipNotice(null), '');
  assert.equal(clipNotice('58'), 'Klip diunduh. 58 detik di rentang itu tidak ada rekamannya, jadi klip lebih pendek.');
  assert.match(clipFailure('no_recording'), /Tidak ada rekaman/);
  assert.match(clipFailure('no_recording'), /belum terunggah/);
  assert.match(clipFailure('clip_busy'), /Coba lagi/);
  assert.match(clipFailure('forbidden'), /tidak berhak/);
  assert.match(clipFailure(undefined), /Coba lagi/);
});
