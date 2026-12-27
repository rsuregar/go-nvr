// fakedrive menjalankan Google Drive palsu di memori, hanya untuk tes ujung ke ujung.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18090", "alamat")
	flag.Parse()
	f := drivetest.New()
	mux := http.NewServeMux()
	mux.Handle("/", f)
	mux.HandleFunc("GET /_files", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(f.Files()) })
	mux.HandleFunc("POST /_cut", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
		if err != nil || n < 1 {
			http.Error(w, "bytes wajib angka positif", http.StatusBadRequest)
			return
		}
		f.CutNextUpload(n)
	})
	mux.HandleFunc("GET /_resumed", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(f.Resumed()) })
	fmt.Fprintln(os.Stderr, "drive palsu di", *addr)
	fmt.Fprintln(os.Stderr, http.ListenAndServe(*addr, mux))
	os.Exit(1)
}
