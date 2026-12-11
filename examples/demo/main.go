package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8091", "listen address")
	name := flag.String("name", "demo-a", "upstream name")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "upstream=%s method=%s path=%s query=%s time=%s\n", *name, r.Method, r.URL.Path, r.URL.RawQuery, time.Now().UTC().Format(time.RFC3339))
	})
	log.Printf("demo upstream %s listening on %s", *name, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
