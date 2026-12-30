import test from 'node:test';
import assert from 'node:assert/strict';
import { ezvizURLs, hikvisionURLs, slugifyCode, rtspHost, guessSubnet, cameraStatus, deviceName, gigabytes } from './public/status.js';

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

test('hikvisionURLs dan slugifyCode menyusun URL channel ISAPI dan kode kamera', () => {
  assert.deepEqual(hikvisionURLs(' 192.168.10.2 ', ' admin ', 'p@ss', 101, 102), {
    main: 'rtsp://admin:p@ss@192.168.10.2:554/Streaming/Channels/101',
    sub: 'rtsp://admin:p@ss@192.168.10.2:554/Streaming/Channels/102',
  });
  assert.equal(hikvisionURLs('192.168.10.2', 'admin', '', 101), null);
  assert.equal(slugifyCode('Gerbang Utama (1)'), 'gerbang-utama-1');
  assert.equal(slugifyCode('  CH 2  '), 'ch-2');
});

test('rtspHost dan guessSubnet membaca IP kamera dan menebak /24 privat', () => {
  assert.equal(rtspHost('rtsp://admin:K@DE/x@192.168.10.20:554/h264/ch1/main/av_stream'), '192.168.10.20');
  assert.equal(rtspHost('rtsp://[fd00::1]:554/ch1/main'), 'fd00::1');
  assert.equal(rtspHost('http://192.168.10.20/'), '');
  assert.equal(guessSubnet([{ rtsp_url: 'rtsp://admin:x@10.20.30.40:554/ch1/main' }]), '10.20.30.0/24');
  assert.equal(guessSubnet([{ rtsp_url: 'rtsp://admin:x@8.8.8.8:554/ch1/main' }]), '192.168.1.0/24');
  assert.equal(guessSubnet([]), '192.168.1.0/24');
});

test('cameraStatus: nonaktif, offline, live, siap live, gagal live, merekam, tidak merekam', () => {
  const camera = { is_active: true, recording: true };
  assert.deepEqual(cameraStatus({ is_active: false, live: true, direct_live: true }, { online: true }), { text: 'Nonaktif', tone: 'off' });
  assert.deepEqual(cameraStatus(camera, { online: false }), { text: 'Offline', tone: 'bad' });
  assert.deepEqual(cameraStatus({ is_active: true, live: true }, { online: false }), { text: 'Live', tone: 'good' });
  assert.deepEqual(cameraStatus({ is_active: true, live_error: 'exit status 8', direct_live: true }, { online: false }), { text: 'Gagal live', tone: 'bad' });
  assert.deepEqual(cameraStatus({ is_active: true, direct_live: true }, { online: false }), { text: 'Siap live', tone: 'off' });
  assert.deepEqual(cameraStatus({ is_active: true, direct_live: true }, undefined), { text: 'Siap live', tone: 'off' });
  assert.deepEqual(cameraStatus({ is_active: true, live: true }, undefined), { text: 'Live', tone: 'good' });
  assert.deepEqual(cameraStatus(camera, { online: true }), { text: 'Merekam', tone: 'good' });
  assert.deepEqual(cameraStatus({ is_active: true }, undefined), { text: 'Tidak merekam', tone: 'bad' });
});

test('nama perangkat: teks peramban diringkas, nama perangkat asli dibiarkan', () => {
  const ua = (s) => `Mozilla/5.0 (${s}`;
  assert.equal(deviceName(ua('Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36')), 'Chrome di Mac');
  assert.equal(deviceName(ua('Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Mobile Safari/537.36')), 'Chrome di Android');
  assert.equal(deviceName(ua('iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1')), 'Safari di iPhone');
  assert.equal(deviceName(ua('Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0')), 'Edge di Windows');
  assert.equal(deviceName(ua('X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0')), 'Firefox di Linux');
  assert.equal(deviceName('samsung SM-A546E'), 'samsung SM-A546E');
  assert.equal(deviceName(''), 'tanpa nama');
});

test('ukuran disk ditulis dengan koma, seperti biasa di Indonesia', () => {
  assert.equal(gigabytes(90_200_000_000), '90,2 GB');
  assert.equal(gigabytes(494_400_000_000), '494,4 GB');
});
