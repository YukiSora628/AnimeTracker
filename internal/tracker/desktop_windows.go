package tracker

import (
	"context"
	"net"
	"net/http"
	"time"

	"animetracker/web"
)

// ServeDesktop initializes the local API and publishes its session before starting the scheduler.
func ServeDesktop(ln net.Listener, root string, ready func(string) error) error {
	host := ln.Addr().String()
	a, e := openApp(root)
	if e != nil {
		return e
	}
	defer a.db.Close()
	a.host, a.token = host, uid()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", a.api)
	mux.HandleFunc("/identity", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Instance", a.token[:12])
		w.WriteHeader(204)
	})
	mux.Handle("/", web.Handler())
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "host", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		mux.ServeHTTP(w, r)
	})}
	if e = ready(a.token); e != nil {
		return e
	}
	done := make(chan struct{})
	go func() { a.worker(); close(done) }()
	go func() {
		<-a.quit
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	e = server.Serve(ln)
	if e == http.ErrServerClosed {
		<-done
		return nil
	}
	return e
}
