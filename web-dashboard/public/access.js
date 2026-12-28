// Siapa boleh melihat apa: hitungan untuk halaman Bagikan akses dan Akun user. Tanpa DOM.
// Kunci sasaran: "g:<id kelompok>", "w:<id gedung>", atau "c:<id kamera>".

// groups hanya diisi untuk Super Admin: kelompok berisi kamera lintas gedung.
export function shareTargets(workspaces, cameras, permissions, selected, groups = []) {
  const granted = new Set(permissions.filter((p) => p.camera_id).map((p) => p.camera_id));
  return [
    ...groups.map((g) => ({ key: `g:${g.id}`, name: `Kelompok ${g.name}` })),
    ...workspaces.map((w) => ({ key: `w:${w.id}`, name: `${w.name} (semua kamera)` })),
    // Kamera hanya didaftar bila punya izin sendiri: 100 kamera terlalu panjang untuk satu daftar.
    ...workspaces.flatMap((w, i) => cameras[i]
      .filter((c) => granted.has(c.id) || selected === `c:${c.id}`)
      .map((c) => ({ key: `c:${c.id}`, name: `${w.name} / ${c.name}` }))),
  ];
}

export function shareRows(key, workspaces, cameras, permissions, groups = []) {
  const [kind, text] = key.split(':');
  const id = Number(text);
  const ofBuilding = (workspace, origin) =>
    permissions.filter((p) => !p.camera_id && p.workspace_id === workspace).map((p) => ({ ...p, origin }));
  const ofGroup = (group) => permissions.filter((p) => p.group_id === group);
  if (kind === 'g') return ofGroup(id).map((p) => ({ ...p, origin: 'kelompok' }));
  if (kind === 'w') return ofBuilding(id, 'gedung');
  const direct = permissions.filter((p) => p.camera_id === id).map((p) => ({ ...p, origin: 'kamera' }));
  // Daftar kamera sejajar dengan daftar gedung.
  const workspace = workspaces[cameras.findIndex((list) => list.some((c) => c.id === id))]?.id;
  const inherited = [
    ...ofBuilding(workspace, 'warisan'),
    ...groups.filter((g) => g.camera_ids.includes(id))
      .flatMap((g) => ofGroup(g.id).map((p) => ({ ...p, origin: 'warisan', via: g.name }))),
  ];
  // Satu orang satu baris: izin kameranya dulu, lalu gedung, lalu kelompok.
  const listed = new Set(direct.map((p) => p.user_id));
  return [...direct, ...inherited.filter((p) => !listed.has(p.user_id) && listed.add(p.user_id))];
}

const SCOPE_FIELDS = { w: 'workspace_id', c: 'camera_id' };

// Isi kiriman izin dari dialog "Beri akses". 'g' berarti semua kelompok yang dicentang.
export function grantScopes(key, groupIds = []) {
  if (key === 'g') return groupIds.map((id) => ({ group_id: id }));
  const [kind, id] = key.split(':');
  return [{ [SCOPE_FIELDS[kind]]: Number(id) }];
}

export function userGroups(user, permissions, groups) {
  const mine = new Set(permissions.filter((p) => p.user_id === user.id).map((p) => p.group_id));
  return groups.filter((g) => mine.has(g.id)).map((g) => g.name);
}

export function roleText(user, permissions, names) {
  if (user.is_super_admin) return 'Super Admin';
  const mine = permissions.filter((p) => p.user_id === user.id);
  const admin = mine.filter((p) => p.role === 'admin').map((p) => names.get(p.workspace_id)).filter(Boolean);
  if (admin.length) return `Admin gedung ${admin.join(', ')}`;
  return mine.length ? 'Penonton' : 'Belum punya akses';
}
