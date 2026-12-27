package api

import "testing"

func TestHealthz(t *testing.T) {
	e := newEnv(t)
	e.want(e.do("GET", "/healthz", nil), 200, `{"status":"ok"}`)
	must(t, e.srv.Store.Close())
	e.want(e.do("GET", "/healthz", nil), 503, `{"error":"database_unavailable"}`)
}
