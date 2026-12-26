package main

import (
	"crypto/subtle"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"animetracker/internal/platform"
	"animetracker/internal/tracker"
)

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
			token, err := platform.Protect(raw, false)
			if err == nil && len(token) >= 12 {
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
	return tracker.ServeDesktop(ln, *root, func(token string) error {
		raw, err := platform.Protect([]byte(token), true)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			return err
		}
		if *silent {
			return nil
		}
		return launch("http://" + host + "/#" + token)
	})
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
