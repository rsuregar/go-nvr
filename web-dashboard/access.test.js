import test from 'node:test';
import assert from 'node:assert/strict';
import { shareTargets, shareRows, roleText, grantScopes, userGroups } from './public/access.js';

const workspaces = [{ id: 1, name: 'SD' }, { id: 2, name: 'TK' }];
const cameras = [[{ id: 10, name: 'Gerbang' }, { id: 11, name: 'Lobi' }], [{ id: 20, name: 'Lobi' }]];
const permissions = [
  { user_id: 1, workspace_id: 1, role: 'admin', can_download: true },
  { user_id: 2, workspace_id: 1, role: 'viewer', can_download: false },
  { user_id: 3, workspace_id: 1, camera_id: 10, role: 'viewer', can_download: true },
  { user_id: 2, workspace_id: 1, camera_id: 10, role: 'viewer', can_download: true },
];

test('yang bisa dibagikan: semua gedung, dan hanya kamera yang punya izin sendiri', () => {
  assert.deepEqual(shareTargets(workspaces, cameras, permissions), [
    { key: 'w:1', name: 'SD (semua kamera)' },
    { key: 'w:2', name: 'TK (semua kamera)' },
    { key: 'c:10', name: 'SD / Gerbang' },
  ]);
  // Kamera yang sedang dipilih tetap terdaftar sesudah izin terakhirnya dicabut.
  assert.deepEqual(shareTargets(workspaces, cameras, [], 'c:20').map((t) => t.key), ['w:1', 'w:2', 'c:20']);
  assert.deepEqual(shareTargets(workspaces, cameras, [], 'c:999').map((t) => t.key), ['w:1', 'w:2']);
});

test('siapa yang bisa melihat gedung: hanya izin gedung itu', () => {
  assert.deepEqual(shareRows('w:1', workspaces, cameras, permissions).map((r) => [r.user_id, r.origin]), [[1, 'gedung'], [2, 'gedung']]);
  assert.deepEqual(shareRows('w:2', workspaces, cameras, permissions), []);
});

test('siapa yang bisa melihat satu kamera: izin kamera itu dan warisan dari gedung', () => {
  const rows = shareRows('c:10', workspaces, cameras, permissions);
  // User 2 punya keduanya: yang tampil izin kameranya, supaya bisa dicabut di sini.
  assert.deepEqual(rows.map((r) => [r.user_id, r.origin]), [[3, 'kamera'], [2, 'kamera'], [1, 'warisan']]);
  assert.deepEqual(shareRows('c:11', workspaces, cameras, permissions).map((r) => r.origin), ['warisan', 'warisan']);
});

test('peran seorang user', () => {
  const names = new Map(workspaces.map((w) => [w.id, w.name]));
  assert.equal(roleText({ is_super_admin: true, id: 9 }, permissions, names), 'Super Admin');
  assert.equal(roleText({ id: 1 }, permissions, names), 'Admin gedung SD');
  assert.equal(roleText({ id: 3 }, permissions, names), 'Penonton');
  assert.equal(roleText({ id: 4 }, permissions, names), 'Belum punya akses');
});

const groups = [{ id: 5, name: 'Parkir', camera_ids: [10, 20] }];
const withGroup = [...permissions, { user_id: 4, workspace_id: 0, group_id: 5, role: 'viewer', can_download: false },
  { user_id: 2, workspace_id: 0, group_id: 5, role: 'viewer', can_download: false }];

test('kelompok bisa dibagikan, dan yang lewat kelompok ikut terlihat di kameranya', () => {
  assert.deepEqual(shareTargets(workspaces, cameras, withGroup, undefined, groups).map((t) => t.key),
    ['g:5', 'w:1', 'w:2', 'c:10']);
  assert.equal(shareTargets(workspaces, cameras, withGroup, undefined, groups)[0].name, 'Kelompok Parkir');
  assert.deepEqual(shareRows('g:5', workspaces, cameras, withGroup, groups).map((r) => [r.user_id, r.origin]),
    [[4, 'kelompok'], [2, 'kelompok']]);
  assert.deepEqual(shareRows('c:20', workspaces, cameras, withGroup, groups).map((r) => [r.user_id, r.origin, r.via]),
    [[4, 'warisan', 'Parkir'], [2, 'warisan', 'Parkir']]);
  // Yang sudah punya izin kamera atau gedung tidak didaftar dua kali.
  assert.deepEqual(shareRows('c:10', workspaces, cameras, withGroup, groups).map((r) => r.user_id), [3, 2, 1, 4]);
  // Izin kelompok tidak muncul di daftar gedung.
  assert.deepEqual(shareRows('w:1', workspaces, cameras, withGroup, groups).map((r) => r.user_id), [1, 2]);
  assert.equal(roleText({ id: 4 }, withGroup, new Map()), 'Penonton');
});

test('beri akses: satu kiriman per kelompok yang dicentang', () => {
  assert.deepEqual(grantScopes('g', [5, 6]), [{ group_id: 5 }, { group_id: 6 }]);
  assert.deepEqual(grantScopes('g', []), []);
  assert.deepEqual(grantScopes('w:1', [5]), [{ workspace_id: 1 }]); // centang kelompok yang tersembunyi diabaikan
  assert.deepEqual(grantScopes('c:10'), [{ camera_id: 10 }]);
});

test('kelompok tiap orang, urut seperti daftar kelompok', () => {
  const list = [{ id: 5, name: 'Parkir' }, { id: 6, name: 'Taman' }, { id: 7, name: 'Lobi' }];
  const mine = [...permissions, { user_id: 3, group_id: 7 }, { user_id: 3, group_id: 5 }, { user_id: 1, group_id: 6 }];
  assert.deepEqual(userGroups({ id: 3 }, mine, list), ['Parkir', 'Lobi']);
  assert.deepEqual(userGroups({ id: 2 }, mine, list), []);
});
