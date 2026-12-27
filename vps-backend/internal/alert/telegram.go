package alert

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Telegram mengirim pesan lewat Bot API. Token ada di alamat, jadi galat disensor.
func Telegram(base, token, chat string) func(context.Context, string) error {
	client := &http.Client{Timeout: 20 * time.Second}
	hide := func(err error) error {
		return errors.New(strings.ReplaceAll(err.Error(), token, "***"))
	}
	return func(ctx context.Context, text string) error {
		body := url.Values{"chat_id": {chat}, "text": {text}}.Encode()
		req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(base, "/")+"/bot"+token+"/sendMessage", strings.NewReader(body))
		if err != nil {
			return hide(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := client.Do(req)
		if err != nil {
			return hide(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("telegram: %s", res.Status)
		}
		return nil
	}
}
