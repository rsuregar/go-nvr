package config

import "testing"

func TestAlertSettings(t *testing.T) {
	load := func(token, chat, api string) (Config, error) {
		t.Setenv("DB_DSN", "x")
		t.Setenv("TELEGRAM_TOKEN", token)
		t.Setenv("TELEGRAM_CHAT_ID", chat)
		t.Setenv("TELEGRAM_API", api)
		return Load()
	}
	if c, err := load("", "", ""); err != nil || c.TelegramToken != "" {
		t.Fatalf("tanpa Telegram harus jalan: %v", err)
	}
	if c, err := load("1:a", "-100", ""); err != nil || c.TelegramAPI != "https://api.telegram.org" {
		t.Fatalf("%v %q", err, c.TelegramAPI)
	}
	if _, err := load("1:a", "-100", "http://127.0.0.1:9000"); err != nil {
		t.Fatal(err)
	}
	// Setengah diisi berarti salah ketik: peringatan tidak boleh diam-diam mati.
	for _, c := range [][3]string{{"1:a", "", ""}, {"", "-100", ""}, {"1:a", "-100", "https://contoh.com"}} {
		if _, err := load(c[0], c[1], c[2]); err == nil {
			t.Errorf("diterima: %q", c)
		}
	}
}
