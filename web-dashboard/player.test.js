import { test } from 'node:test';
import assert from 'node:assert/strict';
import { playLive } from './public/player.js';

// Tanpa STUN peramban hanya menawarkan alamat lokalnya, dan server harus membuka port supaya
// gambar bisa sampai. Dengan STUN keduanya saling menyapa lebih dulu.
test('WebRTC memakai STUN untuk mengenal alamat luarnya', async () => {
  let config;
  globalThis.MediaStream = class { addTrack() {} };
  globalThis.RTCPeerConnection = class {
    constructor(c) { config = c; throw new Error('cukup sampai di sini'); }
  };
  const video = Object.assign(new EventTarget(), { dataset: {}, load() {}, removeAttribute() {} });
  const stop = playLive(video, [{ kind: 'webrtc', url: '/webrtc/a/b/whep' }], () => {});
  await new Promise((done) => setImmediate(done));
  stop();
  assert.match(config?.iceServers?.[0]?.urls ?? '', /^stun:/);
});
