package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"
)

//go:embed web/dist
var ui embed.FS

func protect(b []byte, encrypt bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("数据为空")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var e error
	if encrypt {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, errors.New("无法保护或读取数据，请使用原 Windows 账户")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}
func autostart(enabled bool) error {
	key, _, e := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer key.Close()
	if !enabled {
		e = key.DeleteValue("AnimeTracker")
		if e == registry.ErrNotExist {
			return nil
		}
		return e
	}
	path, e := os.Executable()
	if e != nil {
		return e
	}
	return key.SetStringValue("AnimeTracker", `"`+path+`" -silent`)
}
func launch(url string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}
func run() error {
	root := flag.String("data", filepath.Join(os.Getenv("LOCALAPPDATA"), "AnimeTracker"), "数据目录")
	port := flag.Int("port", 17890, "管理端口")
	silent := flag.Bool("silent", false, "静默运行")
	flag.Parse()
	host := fmt.Sprintf("127.0.0.1:%d", *port)
	path := filepath.Join(*root, "session.bin")
	ln, e := net.Listen("tcp4", host)
	if e != nil {
		if raw, err := os.ReadFile(path); err == nil {
			token, err := protect(raw, false)
			if err == nil {
				hc := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				res, err := hc.Get("http://" + host + "/identity")
				if err == nil {
					res.Body.Close()
					if subtle.ConstantTimeCompare([]byte(res.Header.Get("X-Instance")), []byte(string(token)[:12])) == 1 {
						if *silent {
							return nil
						}
						return launch("http://" + host + "/#" + string(token))
					}
				}
			}
		}
		return fmt.Errorf("本地端口 %d 被占用，请使用其他端口", *port)
	}
	defer ln.Close()
	a, e := openApp(*root)
	if e != nil {
		return e
	}
	defer a.db.Close()
	a.host = host
	a.token = uid()
	raw, e := protect([]byte(a.token), true)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path, raw, 0600); e != nil {
		return e
	}
	sub, e := fs.Sub(ui, "web/dist")
	if e != nil {
		return e
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", a.api)
	mux.HandleFunc("/identity", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Instance", a.token[:12])
		w.WriteHeader(204)
	})
	mux.Handle("/", http.FileServer(http.FS(sub)))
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
	done := make(chan struct{})
	go func() { a.worker(); close(done) }()
	go func() {
		<-a.quit
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	if !*silent {
		if e = launch("http://" + host + "/#" + a.token); e != nil {
			return e
		}
	}
	e = server.Serve(ln)
	if e == http.ErrServerClosed {
		<-done
		return nil
	}
	return e
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		msg, _ := windows.UTF16PtrFromString(e.Error())
		title, _ := windows.UTF16PtrFromString("AnimeTracker")
		windows.MessageBox(0, msg, title, windows.MB_ICONERROR)
		os.Exit(1)
	}
}
