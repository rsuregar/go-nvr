// Memutar satu kamera live: WebRTC lebih dulu, lalu HLS, lalu versi H.264.
const START_TIMEOUT = 20000; // kamera baru menyala saat diminta, dan transcode H.264 butuh beberapa detik
const FROZEN_AFTER = 10000;
const RETRY_AFTER = 5000;

const sleep = (ms, signal) => new Promise((done) => {
  if (signal.aborted) return done();
  const timer = setTimeout(done, ms);
  signal.addEventListener('abort', () => { clearTimeout(timer); done(); }, { once: true });
});

async function webrtc(video, url, signal, fail) {
  // STUN: peramban dan server saling menyapa dari alamat luarnya, tanpa port masuk yang dibuka.
  const pc = new RTCPeerConnection({ iceServers: [{ urls: 'stun:stun.cloudflare.com:3478' }] });
  signal.addEventListener('abort', () => pc.close(), { once: true });
  const stream = new MediaStream();
  video.srcObject = stream;
  pc.addEventListener('track', (e) => stream.addTrack(e.track));
  pc.addEventListener('connectionstatechange', () => ['failed', 'disconnected', 'closed'].includes(pc.connectionState) && fail());
  for (const kind of ['video', 'audio']) pc.addTransceiver(kind, { direction: 'recvonly' });
  await pc.setLocalDescription(await pc.createOffer());
  // MediaMTX tidak memakai trickle ICE di sini: tunggu kandidat terkumpul, sebentar saja.
  await new Promise((done) => {
    if (pc.iceGatheringState === 'complete') return done();
    pc.addEventListener('icegatheringstatechange', () => pc.iceGatheringState === 'complete' && done());
    setTimeout(done, 1000);
  });
  const res = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/sdp' }, body: pc.localDescription.sdp, signal });
  if (!res.ok) throw new Error(`WHEP ${res.status}`);
  await pc.setRemoteDescription({ type: 'answer', sdp: await res.text() });
}

async function hls(video, url, signal, fail) {
  const { default: Hls } = await import('./vendor/hls.mjs');
  if (signal.aborted) return;
  if (Hls.isSupported()) {
    const player = new Hls({ enableWorker: false, lowLatencyMode: true, backBufferLength: 10 });
    signal.addEventListener('abort', () => player.destroy(), { once: true });
    player.on(Hls.Events.ERROR, (_, data) => data.fatal && fail());
    player.loadSource(url);
    player.attachMedia(video);
    return;
  }
  if (!video.canPlayType('application/vnd.apple.mpegurl')) throw new Error('HLS tidak didukung');
  video.addEventListener('error', fail, { signal });
  video.src = url;
}

const PLAYERS = { webrtc, hls };

// attempt memutar satu sumber. Selesai bila sumber itu gagal, macet, atau dihentikan.
async function attempt(video, source, signal, onPlaying) {
  const controller = new AbortController();
  const stop = () => controller.abort();
  signal.addEventListener('abort', stop, { once: true });
  let played = false;
  let moved = Date.now();
  let at = -1;
  video.addEventListener('playing', () => { played = true; moved = Date.now(); onPlaying(); }, { signal: controller.signal });
  const watch = setInterval(() => {
    // Dijeda dari tombol: gambar diam itu disengaja, jangan dianggap macet.
    if (video.dataset.held || video.currentTime !== at) { at = video.currentTime; moved = Date.now(); }
    else if (Date.now() - moved > (played ? FROZEN_AFTER : START_TIMEOUT)) stop();
  }, 1000);
  try {
    await PLAYERS[source.kind](video, source.url, controller.signal, stop);
    if (controller.signal.aborted) return played;
    video.play().catch(() => {});
    await new Promise((done) => controller.signal.addEventListener('abort', done, { once: true }));
  } catch {
    // Sumber ini tidak bisa dipakai; coba berikutnya.
  } finally {
    clearInterval(watch);
    stop();
    signal.removeEventListener('abort', stop);
    video.srcObject = null;
    video.removeAttribute('src');
    video.load();
  }
  return played;
}

// playLive memutar sampai fungsi yang dikembalikan dipanggil. onState: 'memuat' | 'jalan' | 'gagal'.
export function playLive(video, sources, onState) {
  const control = new AbortController();
  const { signal } = control;
  (async () => {
    while (!signal.aborted) {
      let played = false;
      onState('memuat');
      for (const source of sources) {
        if (signal.aborted) return;
        played = await attempt(video, source, signal, () => onState('jalan'));
        if (played) break; // sumber yang tadinya jalan: mulai lagi dari urutan teratas
      }
      if (signal.aborted) return;
      if (!played) onState('gagal');
      await sleep(played ? 1000 : RETRY_AFTER, signal);
    }
  })();
  return () => control.abort();
}
