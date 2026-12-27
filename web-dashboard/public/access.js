// Siapa boleh melihat apa: hitungan untuk halaman Bagikan akses dan Akun user. Tanpa DOM.
// Kunci sasaran: "w:<id gedung>" atau "c:<id kamera>".

export function shareTargets(workspaces, cameras, permissions, selected) {
  const granted = new Set(permissions.filter((p) => p.camera_id).map((p) => p.camera_id));
  return [
    ...workspaces.map((w) => ({ key: `w:${w.id}`, name: `${w.name} (semua kamera)` })),
    // Kamera hanya didaftar bila punya izin sendiri: 100 kamera terlalu panjang untuk satu daftar.
    ...workspaces.flatMap((w, i) => cameras[i]
      .filter((c) => granted.has(c.id) || selected === `c:${c.id}`)
      .map((c) => ({ key: `c:${c.id}`, name: `${w.name} / ${c.name}` }))),
  ];
}

export function shareRows(key, workspaces, cameras, permissions) {
  const [kind, text] = key.split(':');
  const id = Number(text);
  const ofBuilding = (workspace, origin) =>
    permissions.filter((p) => !p.camera_id && p.workspace_id === workspace).map((p) => ({ ...p, origin }));
  if (kind === 'w') return ofBuilding(id, 'gedung');
  const direct = permissions.filter((p) => p.camera_id === id).map((p) => ({ ...p, origin: 'kamera' }));
  // Daftar kamera sejajar dengan daftar gedung.
  const workspace = workspaces[cameras.findIndex((list) => list.some((c) => c.id === id))]?.id;
  const own = new Set(direct.map((p) => p.user_id));
  return [...direct, ...ofBuilding(workspace, 'warisan').filter((p) => !own.has(p.user_id))];
}

export function roleText(user, permissions, names) {
  if (user.is_super_admin) return 'Super Admin';
  const mine = permissions.filter((p) => p.user_id === user.id);
  const admin = mine.filter((p) => p.role === 'admin').map((p) => names.get(p.workspace_id)).filter(Boolean);
  if (admin.length) return `Admin gedung ${admin.join(', ')}`;
  return mine.length ? 'Penonton' : 'Belum punya akses';
}
