// Contoh kelompok untuk sekolah, supaya tidak mulai dari halaman kosong. Tanpa DOM.
// Kamera ikut dicentang bila salah satu kata di namanya berawalan salah satu kata di sini.
const PRESETS = [
  ['Gerbang & pintu masuk', ['gerbang', 'gate', 'masuk', 'lobi', 'lobby']],
  ['Parkir', ['parkir']],
  ['Lapangan & halaman', ['lapangan', 'halaman', 'taman', 'bermain']],
  ['Koridor & tangga', ['koridor', 'lorong', 'selasar', 'tangga']],
  ['Ruang kelas', ['kelas']],
  ['Kantor & guru', ['kantor', 'guru', 'kepsek', 'admin']],
  ['Fasilitas umum', ['masjid', 'musala', 'mushola', 'kantin', 'aula', 'perpus', 'uks']],
];

// Contoh yang namanya belum dipakai, masing-masing dengan kamera yang cocok dari semua gedung.
export function suggestGroups(workspaces, cameras, groups) {
  const used = new Set(groups.map((g) => g.name.trim().toLowerCase()));
  // Daftar kamera sejajar dengan daftar gedung.
  const all = workspaces.flatMap((w, i) => cameras[i]);
  return PRESETS.filter(([name]) => !used.has(name.toLowerCase())).map(([name, keys]) => ({
    name,
    camera_ids: all
      .filter((c) => c.name.toLowerCase().split(/[^a-z]+/).some((word) => keys.some((key) => word.startsWith(key))))
      .map((c) => c.id),
  }));
}
