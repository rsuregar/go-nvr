import test from 'node:test';
import assert from 'node:assert/strict';
import { ezvizURLs, cameraStatus } from './public/status.js';

test('ezvizURLs menyusun alamat main dan sub tanpa mengubah kode', () => {
  assert.deepEqual(ezvizURLs(' 192.168.1.20 ', 'AB@C/D'), {
    main: 'rtsp://admin:AB@C/D@192.168.1.20:554/h264/ch1/main/av_stream',
    sub: 'rtsp://admin:AB@C/D@192.168.1.20:554/h264/ch1/sub/av_stream',
  });
});

test('ezvizURLs kosong bila IP atau kode belum diisi', () => {
  assert.equal(ezvizURLs('', 'ABC'), null);
  assert.equal(ezvizURLs('10.0.0.2', ''), null);
});

test('cameraStatus: nonaktif, STB mati, merekam, tidak merekam', () => {
  const camera = { is_active: true, recording: true };
  assert.deepEqual(cameraStatus({ is_active: false }, { online: true }), { text: 'Nonaktif', tone: 'off' });
  assert.deepEqual(cameraStatus(camera, { online: false }), { text: 'STB mati', tone: 'bad' });
  assert.deepEqual(cameraStatus(camera, { online: true }), { text: 'Merekam', tone: 'good' });
  assert.deepEqual(cameraStatus({ is_active: true }, undefined), { text: 'Tidak merekam', tone: 'bad' });
});
