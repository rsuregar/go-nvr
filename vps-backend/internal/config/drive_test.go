package config

import "testing"

func TestDriveOff(t *testing.T) {
	load := func(value string) (Config, error) {
		t.Setenv("DB_DSN", "x")
		t.Setenv("DRIVE_OFF", value)
		return Load()
	}
	for value, want := range map[string]bool{"": false, "0": false, "1": true} {
		if c, err := load(value); err != nil || c.DriveOff != want {
			t.Errorf("DRIVE_OFF=%q: %v %v", value, c.DriveOff, err)
		}
	}
	// Salah ketik tidak boleh diam-diam berarti salah satu.
	if _, err := load("ya"); err == nil {
		t.Error(`DRIVE_OFF="ya" diterima`)
	}
}
