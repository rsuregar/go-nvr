package finalize

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/clock"
)

func at(clockTime string) time.Time {
	t, err := time.Parse(time.RFC3339, "2026-12-27T"+clockTime+"Z")
	if err != nil {
		panic(err)
	}
	return t
}

func (e *env) raw(names ...string) {
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(e.run, n), []byte(n), 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) names() (out []string) {
	entries, err := os.ReadDir(e.run)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, v := range entries {
		out = append(out, v.Name())
	}
	return out
}

func TestCorrectForward(t *testing.T) {
	e := newEnv(t)
	e.raw("20261227T030000Z.mp4", "20261227T030500Z.mp4", "20261227T050501Z.mp4")
	err := e.Correct(clock.Jump{Step: 2 * time.Hour, NewFrom: at("05:05:00"), NewTo: at("05:05:06")})
	want := []string{"20261227T050000Z.mp4", "20261227T050500Z.mp4", "20261227T050501Z.mp4"}
	if err != nil || !slices.Equal(e.names(), want) {
		t.Fatalf("%v %v", e.names(), err)
	}
}

func TestCorrectBackward(t *testing.T) {
	e := newEnv(t)
	e.raw("20261227T030000Z.mp4", "20261227T030500Z.mp4", "20261227T020501Z.mp4")
	err := e.Correct(clock.Jump{Step: -time.Hour, NewFrom: at("02:05:00"), NewTo: at("02:05:06")})
	want := []string{"20261227T020000Z.mp4", "20261227T020500Z.mp4", "20261227T020501Z.mp4"}
	if err != nil || !slices.Equal(e.names(), want) {
		t.Fatalf("%v %v", e.names(), err)
	}
}

// Menggeser tidak boleh menimpa rekaman lain.
func TestCorrectNeverOverwrites(t *testing.T) {
	e := newEnv(t)
	e.raw("20261227T030000Z.mp4", "20261227T050000Z.mp4")
	if err := e.Correct(clock.Jump{Step: 2 * time.Hour, NewFrom: at("05:00:00"), NewTo: at("05:00:06")}); err != nil {
		t.Fatal(err)
	}
	if len(e.names()) != 2 {
		t.Fatalf("%v", e.names())
	}
}

func TestCorrectSmallStepKeepsNames(t *testing.T) {
	e := newEnv(t)
	e.raw("20261227T030000Z.mp4")
	if err := e.Correct(clock.Jump{Step: 3 * time.Second, NewFrom: at("04:00:00"), NewTo: at("04:00:06")}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.names(), []string{"20261227T030000Z.mp4"}) {
		t.Fatalf("%v", e.names())
	}
}

func TestUncertainMarkedThenCorrected(t *testing.T) {
	e := newEnv(t)
	unsure := true
	e.Uncertain = func() bool { return unsure }
	e.segment("20261227T030000Z.mp4", "libx264", time.Minute)
	e.scan(1, 0)
	before := e.outbox()[0]
	if !before.TimeUncertain {
		t.Fatal("harus ditandai")
	}
	session := filepath.Join(e.OutboxDir, before.SegmentUID+".session")
	os.WriteFile(session, []byte("{}"), 0o600)
	unsure = false
	if err := e.Correct(clock.Jump{Step: 2 * time.Hour, NewFrom: at("05:00:00"), NewTo: at("05:00:06")}); err != nil {
		t.Fatal(err)
	}
	after := e.outbox()[0]
	if after.TimeUncertain || !after.StartedAt.Equal(before.StartedAt.Add(2*time.Hour)) || after.MD5 != before.MD5 {
		t.Fatalf("%+v", after)
	}
	if present(session) {
		t.Fatal("sesi harus dibuang agar server menerima waktu yang baru")
	}
	b, _ := json.Marshal(after)
	if string(b) == "" || after.SegmentUID != before.SegmentUID {
		t.Fatal("uid tidak boleh berubah")
	}
}
