// Package access menjawab satu pertanyaan: boleh atau tidak. Semua aturan hak (PRD 6.2) ada di sini.
package access

// Grants adalah hak seorang user untuk satu permintaan.
type Grants struct {
	Super    bool
	ReadOnly bool // sesi TV: hanya menonton
	// izin per gedung dan per kamera digabung: yang paling longgar berlaku
	Buildings map[int64]Building
	Cameras   map[int64]Camera
}

type Building struct{ Admin, Download bool }

type Camera struct {
	Workspace int64
	Download  bool
}

func (g Grants) View(workspace, camera int64) bool {
	if _, ok := g.Buildings[workspace]; ok || g.Super {
		return true
	}
	_, ok := g.Cameras[camera]
	return ok
}

func (g Grants) Download(workspace, camera int64) bool {
	if g.ReadOnly {
		return false
	}
	b := g.Buildings[workspace]
	return g.Super || b.Admin || b.Download || g.Cameras[camera].Download
}

// Manage: kamera, URL RTSP, dan izin viewer di satu gedung.
func (g Grants) Manage(workspace int64) bool {
	return !g.ReadOnly && (g.Super || g.Buildings[workspace].Admin)
}

// Sees berarti ada sesuatu di gedung itu yang boleh dilihat.
func (g Grants) Sees(workspace int64) bool {
	if _, ok := g.Buildings[workspace]; ok || g.Super {
		return true
	}
	for _, c := range g.Cameras {
		if c.Workspace == workspace {
			return true
		}
	}
	return false
}

// Root: kelola user, gedung, dan kunci STB.
func (g Grants) Root() bool { return g.Super && !g.ReadOnly }

// Admin berarti ada yang bisa dikelola.
func (g Grants) Admin() bool {
	if g.ReadOnly {
		return false
	}
	for _, b := range g.Buildings {
		if b.Admin {
			return true
		}
	}
	return g.Super
}
