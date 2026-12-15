package main

import (
	"io/fs"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// Local UI fixture. No scheduler or qB client is started.
func TestPreviewBrowserFixture(t *testing.T) {
	if os.Getenv("ANIMETRACKER_PREVIEW_QA") != "1" {
		t.Skip("manual browser test")
	}
	a := versionApp(t, 6)
	if os.Getenv("ANIMETRACKER_LIBRARY_QA") == "1" {
		s := libraryFixture(t, a)
		raw, err := pack(Catalog{Title: s.Name, Total: 12, Weekday: "周六", Fetched: time.Now().Unix()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.db.Exec("INSERT INTO catalog VALUES(?,?)", catalogKey(s.Source), raw); err != nil {
			t.Fatal(err)
		}
	}
	a.host = "127.0.0.1:17894"
	a.token = uid()
	sub, e := fs.Sub(ui, "web/dist")
	if e != nil {
		t.Fatal(e)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", a.api)
	mux.Handle("/", http.FileServer(http.FS(sub)))
	ln, e := net.Listen("tcp4", a.host)
	if e != nil {
		t.Fatal(e)
	}
	srv := http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()
	if e := os.MkdirAll("qa", 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile("qa/preview.session", []byte(a.token), 0600); e != nil {
		t.Fatal(e)
	}
	defer os.Remove("qa/preview.session")
	select {
	case <-a.quit:
	case <-time.After(8 * time.Minute):
	}
}
