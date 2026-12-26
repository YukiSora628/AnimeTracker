package tracker

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"animetracker/internal/cloud"
)

// ServerOptions is populated by the Linux entry point and never returned by the API.
type ServerOptions struct {
	Address, DataDir, Password string
	QB                         Settings
	Store                      cloud.Store
	SpaceOK                    func() bool
}

func ServeServer(parent context.Context, opts ServerOptions) error {
	if err := checkRoot(opts.QB.Root); err != nil {
		return err
	}
	a, err := openApp(opts.DataDir)
	if err != nil {
		return err
	}
	defer a.db.Close()
	qb := opts.QB
	qb.Interval = a.cfg.Interval
	addr := opts.Address
	if err := qb.prepare(Settings{}, true); err != nil {
		return err
	}
	a.cfg = qb
	a.host, a.token = addr, uid()
	a.server = &serverMode{qb: qb, store: opts.Store, spaceOK: opts.SpaceOK, wake: make(chan struct{}, 1)}
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	srv := http.Server{Handler: a.serverHandler(opts.Password), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := context.WithCancel(parent)
	defer stop()
	workers := make(chan struct{}, 2)
	go func() { a.worker(); workers <- struct{}{} }()
	go func() { a.uploadLoop(ctx); workers <- struct{}{} }()
	result := make(chan error, 1)
	go func() { result <- srv.Serve(listener) }()
	fmt.Println("AnimeTracker server listening on", addr)
	select {
	case <-ctx.Done():
	case err = <-result:
		stop()
	}
	close(a.quit)
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if e := srv.Shutdown(shutdown); e != nil {
		srv.Close()
	}
	<-workers
	<-workers
	return err
}
