// fakedrive menjalankan Google Drive palsu di memori, hanya untuk tes ujung ke ujung.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive/drivetest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18090", "alamat")
	flag.Parse()
	f := drivetest.New()
	mux := http.NewServeMux()
	mux.Handle("/", f)
	mux.HandleFunc("GET /_files", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(f.Files()) })
	fmt.Fprintln(os.Stderr, "drive palsu di", *addr)
	fmt.Fprintln(os.Stderr, http.ListenAndServe(*addr, mux))
	os.Exit(1)
}
