package tracker

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDesktopLifecycle(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dir := t.TempDir()
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- ServeDesktop(ln, dir, func(token string) error { ready <- token; return nil })
	}()
	var token string
	select {
	case token = <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("desktop startup timed out")
	}
	base := "http://" + ln.Addr().String()
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get(base + "/identity")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 || resp.Header.Get("X-Instance") != token[:12] {
		t.Error("unexpected identity")
	}
	for _, op := range []string{"state", "quit"} {
		r, err := http.NewRequest(http.MethodPost, base+"/api/v1/"+op, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Origin", base)
		r.Header.Set("X-Tracker", token)
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s returned %d", op, res.StatusCode)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("desktop did not stop")
	}
}
