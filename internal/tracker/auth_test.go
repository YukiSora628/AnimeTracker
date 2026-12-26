package tracker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"animetracker/internal/platform"
)

func TestAutoDetect(t *testing.T) {
	for _, tc := range []struct{ ini, want string }{
		{"\ufeff[WebUI]\r\nEnabled=true\r\nPort=10001\r\nAddress=127.0.0.1\r\n[Other]\r\nPort=123", "http://127.0.0.1:10001"},
		{"[Preferences]\nWebUI\\Enabled=true\nWebUI\\Port=9081\nWebUI\\Address=*", "http://127.0.0.1:9081"},
		{"[WebUI]\nEnabled=true", "http://127.0.0.1:8080"},
		{"[WebUI]\nEnabled=false\nPort=9999", ""},
		{"[WebUI]\nEnabled=true\nPort=102345", ""},
		{"[WebUI]\nEnabled=true\nHTTPS\\Enabled=true", ""},
		{"[WebUI]\nEnabled=true\nAddress=192.168.0.2", ""},
		{"[Preferences]\nConnection\\PortRangeMin=1234", ""},
	} {
		addr, err := parseWebUI(strings.NewReader(tc.ini))
		if addr != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("ini=%q got %s, %v", tc.ini, addr, err)
		}
	}
}
func TestLegacySettings(t *testing.T) {
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	ini := filepath.Join(appData, "qBittorrent", "qBittorrent.ini")
	if e := os.Mkdir(filepath.Dir(ini), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(ini, []byte("[WebUI]\nEnabled=true\nPort=10001"), 0600); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	a, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	if a.cfg.Address != "http://127.0.0.1:10001" {
		t.Fatal("new profile did not detect")
	}
	old, e := platform.Protect([]byte(`{"Address":"http://127.0.0.1:9080","User":"old","Password":"original","Interval":20}`), true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.db.Exec("insert into settings values (1,?)", old); e != nil {
		t.Fatal(e)
	}
	a.db.Close()
	a, e = openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	if a.cfg.Auth != "password" || a.cfg.Password != "original" || a.cfg.Address != "http://127.0.0.1:9080" {
		t.Fatal("old profile changed")
	}
	addr, e := a.handle("detect", Input{})
	if e != nil || addr != "http://127.0.0.1:10001" || a.cfg.Address == addr {
		t.Fatal("detect changed saved endpoint")
	}
}
func TestKeyFlow(t *testing.T) {
	key := "qbt_" + strings.Repeat("a1", 14)
	var adds, probes atomic.Int32
	var reject atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("Cookie") != "" || strings.Contains(r.URL.String(), key) {
			t.Error("incorrect bearer transport")
			w.WriteHeader(403)
			return
		}
		if reject.Load() {
			probes.Add(1)
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/v2/app/version":
			fmt.Fprint(w, "v5.3.1.10")
		case "/api/v2/app/webapiVersion":
			fmt.Fprint(w, "2.16.0")
		case "/api/v2/torrents/info":
			fmt.Fprint(w, "[]")
		case "/api/v2/torrents/add":
			adds.Add(1)
			w.WriteHeader(202)
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	a, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	cfg := Settings{Root: dir, Auth: "key", APIKey: key, Address: srv.URL, Interval: 20, Password: "ignore-this"}
	v, e := a.handle("test", Input{Config: cfg})
	if e != nil || !strings.Contains(v.(string), "v5.3.1.10") || a.cfg.configured() {
		t.Fatal("test login", e)
	}
	if _, e = a.handle("settings", Input{Config: cfg}); e != nil {
		t.Fatal(e)
	}
	a.db.Close()
	raw, e := os.ReadFile(filepath.Join(dir, "tracker.db"))
	if e != nil || bytes.Contains(raw, []byte(key)) {
		t.Fatal("plaintext key")
	}
	a, e = openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	if a.cfg.Password != "" || a.cfg.APIKey != key {
		t.Fatal("key persistence")
	}
	state, e := a.handle("state", Input{})
	if e != nil {
		t.Fatal(e)
	}
	response, _ := json.Marshal(state)
	if bytes.Contains(response, []byte(key)) || !state.(map[string]any)["configured"].(bool) {
		t.Fatal("state redaction")
	}
	redacted := state.(map[string]any)["settings"].(Settings)
	if _, e = a.handle("test", Input{Config: redacted}); e != nil {
		t.Fatal("reuse", e)
	}
	for _, bad := range []Settings{{Auth: "password", Address: srv.URL}, {Auth: "key", Address: "http://127.0.0.1:1"}, {Auth: "key", Address: srv.URL, APIKey: "bad"}, {Auth: "key", Address: "http://example.com:8080", APIKey: key}} {
		if bad.prepare(a.cfg, true) == nil {
			t.Fatal("accepted invalid credentials")
		}
	}
	a.cycle()
	if a.client == nil {
		t.Fatal(a.problem)
	}
	if _, e = a.client.lookup(strings.Repeat("0", 40)); e != nil {
		t.Fatal(e)
	}
	if e = a.client.add(strings.Repeat("0", 40), dir, nil); e != nil || adds.Load() != 1 {
		t.Fatal("add", e)
	}
	reject.Store(true)
	_, e = a.client.lookup("0")
	if e == nil || !strings.Contains(e.Error(), "API Key") {
		t.Fatal("unexpected auth response")
	}
	a.offline(a.client, e)
	a.cycle()
	a.cycle()
	if probes.Load() != 1 || !a.blocked {
		t.Fatal("repeated rejected key")
	}
	reject.Store(false)
	if _, e = a.handle("settings", Input{Config: redacted}); e != nil {
		t.Fatal(e)
	}
	a.cycle()
	if a.client == nil || a.blocked {
		t.Fatal("failed to reconnect")
	}
}
