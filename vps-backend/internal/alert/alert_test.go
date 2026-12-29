package alert

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

var ctx = context.Background()

type rig struct {
	t    *testing.T
	s    *store.Store
	fake *drivetest.Fake
	job  *Job
	now  time.Time
	sent []string
	down error
	ws   int64
	cams []int64
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, s: storetest.New(t), fake: drivetest.New(), now: time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(r.fake)
	t.Cleanup(srv.Close)
	r.job = &Job{Store: r.s, Drive: drivetest.Client(srv.URL), Now: func() time.Time { return r.now },
		Send: func(_ context.Context, text string) error {
			if r.down != nil {
				return r.down
			}
			r.sent = append(r.sent, text)
			return nil
		}}
	var err error
	r.ws, err = r.s.CreateWorkspace(ctx, store.Workspace{Slug: "sd", Name: "Gedung SD", Timezone: "Asia/Jakarta"}, [32]byte{})
	r.must(err)
	for _, code := range []string{"gerbang", "parkir"} {
		id, err := r.s.CreateCamera(ctx, store.Camera{WorkspaceID: r.ws, Code: code, Name: code, RTSPURL: "rtsp://x/" + code, IsActive: true})
		r.must(err)
		r.cams = append(r.cams, id)
	}
	return r
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

// beat meniru heartbeat STB; recording berisi kamera yang sedang merekam.
func (r *rig) beat(data store.NodeData, recording ...int64) {
	r.t.Helper()
	r.must(r.s.SaveNode(ctx, r.ws, r.now, data))
	for _, id := range recording {
		r.must(r.s.SaveCameraStatus(ctx, r.ws, id, store.CameraStatus{LastRecordingAt: r.now}))
	}
}

// run menjalankan satu putaran dan memeriksa potongan teks yang harus ada di pesannya.
func (r *rig) run(what string, parts ...string) {
	r.t.Helper()
	before := len(r.sent)
	r.must(r.job.Run(ctx))
	if len(parts) == 0 {
		if len(r.sent) != before {
			r.t.Errorf("%s: tidak boleh ada pesan: %q", what, r.sent[before:])
		}
		return
	}
	if len(r.sent) != before+1 {
		r.t.Fatalf("%s: %d pesan, mau 1", what, len(r.sent)-before)
	}
	for _, p := range parts {
		if !strings.Contains(r.sent[before], p) {
			r.t.Errorf("%s: %q tidak memuat %q", what, r.sent[before], p)
		}
	}
}

func (r *rig) pass(d time.Duration) { r.now = r.now.Add(d) }

func TestNodeOffline(t *testing.T) {
	r := newRig(t)
	r.run("STB yang belum pernah terhubung diam")
	r.beat(store.NodeData{}, r.cams...)
	r.pass(2 * time.Minute)
	r.run("belum 150 detik")
	r.pass(time.Minute)
	r.run("hilang", "Gedung SD: STB tidak terhubung", "10.00")
	r.pass(20 * time.Minute)
	r.run("satu kejadian satu pesan, kamera tidak ikut dilaporkan")
	r.beat(store.NodeData{})
	r.run("pulih", "Gedung SD: STB terhubung lagi")
	r.pass(9 * time.Minute)
	r.beat(store.NodeData{})
	r.run("kamera diberi 10 menit sesudah STB pulih")
	r.pass(2 * time.Minute)
	r.beat(store.NodeData{}, r.cams[0])
	r.run("tetap mati", "Gedung SD - parkir: tidak merekam")
	if strings.Contains(r.sent[len(r.sent)-1], "gerbang") {
		t.Error("kamera yang merekam ikut dilaporkan")
	}
}

func TestCameraStopsAndReturns(t *testing.T) {
	r := newRig(t)
	r.beat(store.NodeData{}, r.cams[0]) // parkir belum pernah merekam
	r.run("baru terlihat")
	for range 10 {
		r.pass(time.Minute)
		r.beat(store.NodeData{}, r.cams[0])
		r.run("belum lewat 10 menit")
	}
	r.pass(time.Minute)
	r.beat(store.NodeData{}, r.cams[0])
	r.run("belum pernah merekam", "parkir: tidak merekam")
	r.pass(11 * time.Minute)
	r.beat(store.NodeData{}, r.cams[1])
	r.run("tukar keadaan", "gerbang: tidak merekam", "parkir: merekam lagi")

	cam, err := r.s.CameraByID(ctx, r.cams[0])
	r.must(err)
	cam.IsActive = false
	r.must(r.s.UpdateCamera(ctx, cam))
	r.beat(store.NodeData{}, r.cams[1])
	r.run("kamera dinonaktifkan: diam")
}

func TestSendFailureIsRetried(t *testing.T) {
	r := newRig(t)
	r.beat(store.NodeData{}, r.cams...)
	r.pass(5 * time.Minute)
	r.down = errors.New("internet putus")
	if err := r.job.Run(ctx); err == nil {
		t.Error("gagal kirim harus dilaporkan")
	}
	r.down = nil
	r.run("dikirim begitu bisa", "STB tidak terhubung")
	// Server dimulai ulang: keadaan ada di database.
	r.job = &Job{Store: r.s, Drive: r.job.Drive, Now: r.job.Now, Send: r.job.Send}
	r.run("tidak dikirim ulang")
}

func TestDroppedAndQueue(t *testing.T) {
	r := newRig(t)
	beat := func(d store.NodeData) { r.beat(d, r.cams...) }
	beat(store.NodeData{Dropped: 0, Queue: 24})
	r.run("antrean wajar")
	beat(store.NodeData{Dropped: 3, Queue: 25})
	r.run("terbuang dan menumpuk", "3 potongan", "antrean unggah menumpuk (25")
	beat(store.NodeData{Dropped: 3, Queue: 14})
	r.run("sama, diam")
	beat(store.NodeData{Dropped: 5, Queue: 11})
	r.run("tambah dan pulih", "2 potongan", "antrean unggah kembali normal")
}

func TestDriveQuota(t *testing.T) {
	r := newRig(t)
	r.fake.SetQuota(1000, 890)
	r.run("masih longgar")
	r.fake.SetQuota(1000, 900)
	r.run("90%", "Google Drive terisi 90%")
	r.run("sekali saja")
	rec, err := r.s.InsertRecording(ctx, store.Recording{SegmentUID: strings.Repeat("a", 32), CameraID: r.cams[0],
		StartedAt: r.now.Add(-72 * time.Hour), DurationMS: 1, FileSize: 1, MD5: strings.Repeat("0", 32)})
	r.must(err)
	r.must(r.s.MarkReady(ctx, rec.ID))
	r.fake.SetQuota(1000, 960)
	r.run("95%", "96%", "3 hari")
	r.fake.SetQuota(1000, 100)
	r.run("turun diam-diam")
	r.fake.SetQuota(1000, 910)
	r.run("penuh lagi dilaporkan lagi", "91%")
	r.fake.SetQuota(0, 999999)
	r.run("tanpa batas: tidak ada yang dihitung")
}

func TestDriveTokenRejected(t *testing.T) {
	r := newRig(t)
	r.fake.Fail(500)
	r.run("Drive sedang galat: bukan soal token")
	r.fake.Fail(401)
	r.run("token ditolak", "Drive menolak token", "mulai ulang")
	r.run("sekali saja")
	r.fake.Fail(0)
	r.run("pulih", "Drive bisa dipakai lagi")
}

func TestDriveProlongedOutage(t *testing.T) {
	r := newRig(t)
	r.fake.Fail(500)
	r.run("galat pertama dicatat tanpa pesan")
	r.pass(14 * time.Minute)
	r.run("belum 15 menit tetap diam")
	r.pass(time.Minute)
	r.run("lewat 15 menit diberi tahu", "Google Drive tidak bisa dihubungi lebih dari 15 menit")
	r.pass(10 * time.Minute)
	r.run("sekali saja selama masih mati")
	r.fake.Fail(0)
	r.run("pulih", "Google Drive bisa dihubungi lagi")
	r.run("tidak diulang")
}

func TestTelegram(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.URL.Path + " " + string(body)
		if strings.Contains(string(body), "tolak") {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	send := Telegram(srv.URL, "123:RAHASIA", "-100")
	if err := send(ctx, "halo dunia"); err != nil || got != "/bot123:RAHASIA/sendMessage chat_id=-100&text=halo+dunia" {
		t.Errorf("%v %q", err, got)
	}
	if err := send(ctx, "tolak"); err == nil || strings.Contains(err.Error(), "RAHASIA") {
		t.Errorf("galat tanpa token: %v", err)
	}
	unreachable := Telegram("http://127.0.0.1:1", "123:RAHASIA", "-100")
	if err := unreachable(ctx, "x"); err == nil || strings.Contains(err.Error(), "RAHASIA") {
		t.Errorf("galat jaringan tanpa token: %v", err)
	}
}

// Retensi menahan pemakaian di sekitar 95%: pesannya tidak boleh naik turun.
func TestDriveQuotaDoesNotFlap(t *testing.T) {
	r := newRig(t)
	at := func(used int64, what string, parts ...string) {
		t.Helper()
		r.fake.SetQuota(1000, used)
		r.run(what, parts...)
	}
	at(900, "90%", "90%")
	at(960, "95%", "96%")
	at(940, "sedikit turun: diam")
	at(960, "naik lagi: diam")
	at(920, "masih di dekat batas: diam")
	at(900, "turun lewat 90: tidak mengumumkan 90% saat turun")
	at(875, "masih di dekat 90: diam")
	at(900, "naik lagi: diam")
	at(860, "benar-benar turun: diam")
	at(910, "penuh lagi", "91%")
}

// Gangguan besar tidak boleh dipotong: semua kamera harus sampai, dalam beberapa pesan.
func TestBigOutageIsSplit(t *testing.T) {
	r := newRig(t)
	var names []string
	for i := range 60 {
		name := fmt.Sprintf("kamera-%02d %s", i, strings.Repeat("x", 30))
		id, err := r.s.CreateCamera(ctx, store.Camera{WorkspaceID: r.ws, Code: fmt.Sprintf("k%02d", i), Name: name, RTSPURL: "rtsp://x/k", IsActive: true})
		r.must(err)
		r.cams = append(r.cams, id)
		names = append(names, name)
	}
	r.beat(store.NodeData{}, r.cams...)
	r.pass(11 * time.Minute)
	r.beat(store.NodeData{}, r.cams[0], r.cams[1])

	// Pesan kedua gagal: yang belum terkirim dikirim pada putaran berikutnya, yang sudah tidak diulang.
	good := r.job.Send
	calls := 0
	r.job.Send = func(ctx context.Context, text string) error {
		if calls++; calls == 2 {
			return errors.New("internet putus")
		}
		return good(ctx, text)
	}
	if err := r.job.Run(ctx); err == nil {
		t.Fatal("gagal kirim harus dilaporkan")
	}
	r.job.Send = good
	r.must(r.job.Run(ctx))
	r.run("semua sudah sampai")

	all := strings.Join(r.sent, "\n")
	for _, m := range r.sent {
		if len(m) > maxMessage {
			t.Errorf("pesan %d byte", len(m))
		}
	}
	for _, name := range names {
		if n := strings.Count(all, name); n != 1 {
			t.Errorf("%s: disebut %d kali", name, n)
		}
	}
}

func TestReenabledCameraGetsTenMinutes(t *testing.T) {
	r := newRig(t)
	r.beat(store.NodeData{}, r.cams...)
	setActive := func(active bool) {
		cam, err := r.s.CameraByID(ctx, r.cams[1])
		r.must(err)
		cam.IsActive = active
		r.must(r.s.UpdateCamera(ctx, cam))
	}
	setActive(false)
	for range 30 { // lama dinonaktifkan
		r.pass(time.Minute)
		r.beat(store.NodeData{}, r.cams[0])
		r.run("nonaktif: diam")
	}
	setActive(true)
	r.pass(time.Minute)
	r.beat(store.NodeData{}, r.cams[0])
	r.run("baru diaktifkan lagi: diberi waktu")
	r.pass(8 * time.Minute)
	r.beat(store.NodeData{}, r.cams[0])
	r.run("belum lewat 10 menit")
	r.pass(2 * time.Minute)
	r.beat(store.NodeData{}, r.cams[0])
	r.run("tetap tidak merekam", "parkir: tidak merekam")
}
