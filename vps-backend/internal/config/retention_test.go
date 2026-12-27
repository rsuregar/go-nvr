package config

import "testing"

func TestRetentionDays(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	for value, want := range map[string]int{"": 30, "7": 7} {
		t.Setenv("RETENTION_DAYS", value)
		if c, err := Load(); err != nil || c.RetentionDays != want {
			t.Errorf("%q: %d %v", value, c.RetentionDays, err)
		}
	}
}

func TestRetentionDaysInvalid(t *testing.T) {
	t.Setenv("DB_DSN", "x")
	for _, value := range []string{"0", "-1", "30d", " ", "3651", "999999"} {
		t.Setenv("RETENTION_DAYS", value)
		if _, err := Load(); err == nil {
			t.Errorf("%q diterima", value)
		}
	}
}
