// Package alert memberi tahu pemilik lewat Telegram bila ada yang mati atau hampir penuh (PRD 6.8).
// Keadaan disimpan di database, jadi server yang dimulai ulang tidak mengirim ulang.
package alert

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	nodeSilent     = 150 * time.Second // STB mengirim heartbeat tiap 60 detik
	cameraSilent   = 10 * time.Minute
	driveDownAfter = 15 * time.Minute
	queuePerCam    = 12 // sekitar satu jam segmen per kamera
	maxErrorShown  = 120
	maxMessage     = 4000 // batas Telegram 4096
)

type Job struct {
	Store *store.Store
	Drive *drive.Client
	Send  func(ctx context.Context, text string) error
	Now   func() time.Time
}

// round mengumpulkan pesan satu putaran beserta perubahan keadaan yang baru disimpan
// sesudah pesannya terkirim.
type round struct {
	j     *Job
	now   time.Time
	marks map[store.AlertKey]store.Alert
	steps []step
}

// step adalah satu baris pesan atau satu perubahan keadaan, menurut urutan terjadinya.
type step struct {
	line  string
	apply func(context.Context) error
}

func (r *round) on(kind string, subject int64) bool {
	_, ok := r.marks[store.AlertKey{Kind: kind, Subject: subject}]
	return ok
}

func (r *round) say(line string) {
	if line != "" {
		r.steps = append(r.steps, step{line: line})
	}
}

func (r *round) then(apply func(context.Context) error) {
	r.steps = append(r.steps, step{apply: apply})
}

func (r *round) set(kind string, subject, value int64) {
	r.then(func(ctx context.Context) error {
		return r.j.Store.SetAlert(ctx, store.AlertKey{Kind: kind, Subject: subject}, value, r.now)
	})
}

func (r *round) clear(kind string, subject int64) {
	r.then(func(ctx context.Context) error {
		return r.j.Store.DeleteAlert(ctx, store.AlertKey{Kind: kind, Subject: subject})
	})
}

// toggle melaporkan saat keadaan menjadi buruk, dan sekali lagi saat pulih.
func (r *round) toggle(kind string, subject int64, bad bool, broke, fixed string) {
	switch {
	case bad && !r.on(kind, subject):
		r.say(broke)
		r.set(kind, subject, 0)
	case !bad && r.on(kind, subject):
		r.say(fixed)
		r.clear(kind, subject)
	}
}

// Run memeriksa semuanya sekali, lalu mengirim temuannya.
func (j *Job) Run(ctx context.Context) error {
	marks, err := j.Store.Alerts(ctx)
	if err != nil {
		return err
	}
	r := &round{j: j, now: j.Now(), marks: marks}
	workspaces, err := j.Store.Workspaces(ctx)
	if err != nil {
		return err
	}
	for _, ws := range workspaces {
		if err := r.building(ctx, ws); err != nil {
			return err
		}
	}
	if err := r.storage(ctx); err != nil {
		return err
	}
	return r.send(ctx)
}

// send menggabungkan baris menjadi pesan sebesar batas Telegram. Keadaan sebuah baris baru disimpan
// sesudah pesan yang memuatnya terkirim, jadi yang gagal dicoba lagi dan tidak ada yang terpotong.
func (r *round) send(ctx context.Context) error {
	var text strings.Builder
	var applies []func(context.Context) error
	flush := func() error {
		if text.Len() > 0 {
			if err := r.j.Send(ctx, text.String()); err != nil {
				return fmt.Errorf("kirim peringatan: %w", err)
			}
			text.Reset()
		}
		for _, apply := range applies {
			// Pesan sudah terkirim: catat walau server sedang dimatikan, supaya tidak terkirim ulang.
			if err := apply(context.WithoutCancel(ctx)); err != nil {
				return err
			}
		}
		applies = nil
		return nil
	}
	for _, s := range r.steps {
		if s.apply != nil {
			applies = append(applies, s.apply)
			continue
		}
		if text.Len() > 0 && text.Len()+1+len(s.line) > maxMessage {
			if err := flush(); err != nil {
				return err
			}
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(s.line)
	}
	return flush()
}

func (r *round) building(ctx context.Context, ws store.Workspace) error {
	node, err := r.j.Store.Node(ctx, ws.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // STB belum pernah terhubung: sedang dipasang
	}
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(ws.Timezone)
	if err != nil {
		zone = time.UTC
	}
	if r.now.Sub(node.LastSeenAt) > nodeSilent {
		r.toggle("stb", ws.ID, true, fmt.Sprintf("🔴 %s: STB tidak terhubung sejak %s.", ws.Name, node.LastSeenAt.In(zone).Format("15.04")), "")
		return nil // kamera tidak bisa dinilai selama STB hilang
	}
	if r.on("stb", ws.ID) {
		r.say(fmt.Sprintf("🟢 %s: STB terhubung lagi.", ws.Name))
		r.clear("stb", ws.ID)
		r.set("stb-back", ws.ID, 0)
		return nil
	}
	cameras, err := r.j.Store.CamerasByWorkspace(ctx, ws.ID)
	if err != nil {
		return err
	}
	// Sesudah STB pulih, rekaman butuh waktu untuk jalan lagi.
	back, recovering := r.marks[store.AlertKey{Kind: "stb-back", Subject: ws.ID}]
	recovering = recovering && r.now.Sub(back.At) < cameraSilent
	active := 0
	for _, cam := range cameras {
		if !cam.IsActive {
			r.toggle("camera", cam.ID, false, "", "")
			r.set("camera-off", cam.ID, 0) // saat diaktifkan lagi, sepuluh menitnya dihitung dari sini
			continue
		}
		active++
		if recovering {
			continue
		}
		if err := r.camera(ctx, ws, cam); err != nil {
			return err
		}
	}
	r.queue(ws, node.Data, active)
	return nil
}

func (r *round) camera(ctx context.Context, ws store.Workspace, cam store.Camera) error {
	st, err := r.j.Store.CameraStatus(ctx, cam.ID)
	if err != nil {
		return err
	}
	last := st.LastRecordingAt
	if last.IsZero() {
		// Belum pernah merekam: sepuluh menitnya dihitung sejak pertama terlihat.
		first, seen := r.marks[store.AlertKey{Kind: "camera-new", Subject: cam.ID}]
		if !seen {
			return r.j.Store.SetAlert(ctx, store.AlertKey{Kind: "camera-new", Subject: cam.ID}, 0, r.now)
		}
		last = first.At
	}
	if off := r.marks[store.AlertKey{Kind: "camera-off", Subject: cam.ID}]; off.At.After(last) {
		last = off.At
	}
	broke := fmt.Sprintf("🔴 %s - %s: tidak merekam lebih dari 10 menit.", ws.Name, cam.Name)
	if st.LastError != "" {
		text := []rune(st.LastError)
		broke += " " + string(text[:min(len(text), maxErrorShown)])
	}
	r.toggle("camera", cam.ID, r.now.Sub(last) > cameraSilent, broke, fmt.Sprintf("🟢 %s - %s: merekam lagi.", ws.Name, cam.Name))
	return nil
}

func (r *round) queue(ws store.Workspace, data store.NodeData, active int) {
	// Jumlah terbuang di STB bertambah terus; yang dilaporkan hanya selisihnya.
	seen := r.marks[store.AlertKey{Kind: "dropped", Subject: ws.ID}].Value
	if int64(data.Dropped) != seen {
		if more := int64(data.Dropped) - seen; more > 0 {
			r.say(fmt.Sprintf("⚠️ %s: %d potongan rekaman terbuang karena disk STB penuh.", ws.Name, more))
		}
		r.set("dropped", ws.ID, int64(data.Dropped))
	}
	limit := queuePerCam * max(active, 1)
	// Pulih baru dianggap bila sudah di bawah separuh, supaya tidak bolak-balik.
	bad := data.Queue > limit || (r.on("queue", ws.ID) && data.Queue >= limit/2)
	r.toggle("queue", ws.ID, bad,
		fmt.Sprintf("⚠️ %s: antrean unggah menumpuk (%d potongan). Periksa internet gedung.", ws.Name, data.Queue),
		fmt.Sprintf("🟢 %s: antrean unggah kembali normal.", ws.Name))
}

func (r *round) storage(ctx context.Context) error {
	limit, usage, err := r.j.Drive.Quota(ctx)
	rejected := drive.IsAuth(err)
	if err != nil && !rejected {
		since, seen := r.marks[store.AlertKey{Kind: "drive-err-at", Subject: 0}]
		if !seen {
			return r.j.Store.SetAlert(ctx, store.AlertKey{Kind: "drive-err-at", Subject: 0}, 0, r.now)
		}
		if r.now.Sub(since.At) >= driveDownAfter {
			r.toggle("drive-down", 0, true,
				"🔴 Google Drive tidak bisa dihubungi lebih dari 15 menit. Periksa koneksi server atau status Google Drive.",
				"")
		}
		return nil
	}
	if r.on("drive-err-at", 0) {
		r.clear("drive-err-at", 0)
	}
	r.toggle("drive-down", 0, false, "", "🟢 Google Drive bisa dihubungi lagi.")
	r.toggle("drive-token", 0, rejected,
		"🔴 Google Drive menolak token: rekaman tidak bisa diunggah. Jalankan drive-login lagi di server, lalu mulai ulang server.",
		"🟢 Google Drive bisa dipakai lagi.")
	if rejected {
		return nil
	}
	var percent int64
	if limit > 0 { // nol berarti tanpa batas
		percent = usage * 100 / limit
	}
	// Retensi menahan pemakaian di sekitar 95%, jadi keadaan baru dianggap pulih setelah turun
	// beberapa persen. Peringatan 90% tidak diumumkan saat turun dari 95%.
	high := percent >= 90 || (r.on("drive90", 0) && percent >= 87)
	warning := ""
	if percent < 95 {
		warning = fmt.Sprintf("⚠️ Google Drive terisi %d%%.", percent)
	}
	r.toggle("drive90", 0, high, warning, "")
	full := percent >= 95 || (r.on("drive95", 0) && percent >= 92)
	if !full || r.on("drive95", 0) {
		r.toggle("drive95", 0, full, "", "")
		return nil
	}
	text := fmt.Sprintf("🔴 Google Drive terisi %d%%: rekaman tertua dihapus lebih awal.", percent)
	oldest, err := r.j.Store.OldestRecordings(ctx, r.now, 1)
	if err != nil {
		return err
	}
	if len(oldest) == 1 {
		text += fmt.Sprintf(" Rekaman tertua saat ini berumur %d hari.", int(r.now.Sub(oldest[0].StartedAt).Hours()/24))
	}
	r.toggle("drive95", 0, true, text, "")
	return nil
}
