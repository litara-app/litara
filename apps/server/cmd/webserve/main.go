// Command webserve serves a built web directory with the production handlers
// and headers, without a database: the application and, under /reader/, the
// reader on one origin (ADR-0131). It exists for local browser isolation tests
// only; it is not a deployment entry point.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/webui"
)

func main() {
	dir := flag.String("dir", "../web/dist", "built web directory")
	addr := flag.String("addr", "127.0.0.1:8099", "listen address")
	reader := flag.String("reader", "on", "web reader on or off")
	flag.Parse()
	// Test-only: a browser that sends the cookie litara_test_reader=off sees the reader turned off, so one server
	// can show both states to parallel test browsers. The real server has no such switch.
	enabled := func(r *http.Request) bool {
		c, err := r.Cookie("litara_test_reader")
		return *reader == "on" && (err != nil || c.Value != "off")
	}
	srv := &http.Server{Addr: *addr, Handler: webui.App(os.DirFS(*dir), webui.Options{ReaderEnabled: enabled}), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
