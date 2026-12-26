package tracker

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParsing(t *testing.T) {
	for title, n := range map[string]int{"[甲组] 天空 [07] [1080P] [CHS]": 7, "第 12 话": 12, "示例 - 08v2 [1080P]": 8, "S02E07 1080p": 7, "合集 01-12": 0, "[07.5]": 0, "[02] SP": 0, "2026 1080p x265": 0, "示例 [07] [08]": 0} {
		if got, _ := parseTitle(title, Rule{}); got != n {
			t.Errorf("%s got %d expected %d", title, got, n)
		}
	}
	if n, r := parseTitle("天空 - 13 [简中] [1080p]", Rule{Offset: -12, Language: "简中", Quality: "1080p"}); n != 1 || r != "" {
		t.Fatal(n, r)
	}
	if _, r := parseTitle("[07] [繁中] [720p]", Rule{Language: "简中"}); r == "" {
		t.Fatal("filter")
	}
}
func TestTorrent(t *testing.T) {
	pieces := sha1.Sum([]byte("hello"))
	info := "d6:lengthi5e4:name5:a.txt12:piece lengthi16384e6:pieces20:" + string(pieces[:]) + "e"
	if got := torrentID([]byte("d4:info" + info + "e")); got != fmt.Sprintf("%x", sha1.Sum([]byte(info))) {
		t.Fatal(got)
	}
	for _, b := range []string{"", "d4:info", "i-1", "l3:ss", "d4:infodee", "d4:info99999999999:", "de"} {
		if torrentID([]byte(b)) != "" {
			t.Fatal("bad accepted")
		}
	}
}

type stub func(*http.Request) (*http.Response, error)

func (f stub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func rss(numbers ...int) string {
	data := "<rss version=\"2.0\"><channel><title>自制测试</title>"
	for _, n := range numbers {
		data += fmt.Sprintf(`<item><title>[组] 夏末列车 [%02d] [1080p] [CHS]</title><enclosure type="application/x-bittorrent" url="magnet:?xt=urn:btih:%040x" length="9"/></item>`, n, n)
	}
	return data + "</channel></rss>"
}
func TestPreviewQueueAndRecovery(t *testing.T) {
	dir := t.TempDir()
	a, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	payload := rss(8, 7)
	a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	a.cfg.Root = filepath.Join(dir, "out")
	rule := Rule{Name: "夏末列车", Folder: "夕阳", Quarter: "2026-10", Source: "https://example.org/rss?token=secrettest", Language: "简中", Quality: "1080p", Total: 11}
	x, e := a.handle("preview", Input{Rule: rule})
	if e != nil {
		t.Fatal(e)
	}
	p := x.(map[string]any)
	if p["start"] != 1 {
		t.Fatalf("%+v", p)
	}
	payload = rss(9, 8, 7)
	params := Input{Preview: p["key"].(string), Rule: Rule{Start: 9}}
	y, e := a.handle("save", params)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.handle("save", params); e == nil {
		t.Fatal("replayed preview")
	}
	id := y.(string)
	a.cycle()
	s, e := a.get(id)
	if e != nil || len(s.Episodes) != 1 || s.Episodes[9].Status != "queued" {
		t.Fatal(e, s)
	}
	edit, err := a.handle("preview", Input{ID: id, Revision: s.Revision, Rule: rule})
	if err != nil || edit.(map[string]any)["start"] != 9 {
		t.Fatal("edit changed start", err)
	}
	state, _ := a.handle("state", Input{})
	raw, _ := json.Marshal(state)
	if bytes.Contains(raw, []byte("secrettest")) || bytes.Contains(raw, []byte("magnet:")) {
		t.Fatal("leaked link")
	}
	var calls atomic.Int32
	var complete atomic.Bool
	q := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/auth/login" && r.Header.Get("Cookie") != "SID=test" {
			t.Error("missing session")
		}
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "test", Path: "/"})
			fmt.Fprint(w, "Ok.")
		case "/api/v2/app/version":
			fmt.Fprint(w, "v4.6.3.10")
		case "/api/v2/app/webapiVersion":
			fmt.Fprint(w, "2.9.3")
		case "/api/v2/torrents/add":
			if r.FormValue("autoTMM") != "false" || r.FormValue("savepath") != s.Folder || r.FormValue("urls") != "magnet:?xt=urn:btih:"+fmt.Sprintf("%040x", 9) {
				t.Error("invalid multipart")
			}
			calls.Add(1)
			w.WriteHeader(503)
		case "/api/v2/torrents/info":
			if calls.Load() == 0 {
				fmt.Fprint(w, "[]")
				return
			}
			progress := 0.5
			if complete.Load() {
				progress = 1
			}
			fmt.Fprintf(w, `[{"hash":"%040x","progress":%f,"state":"downloading"}]`, 9, progress)
		default:
			t.Error("unexpected route")
		}
	}))
	defer q.Close()
	cfg := a.cfg
	cfg.Address = q.URL
	cfg.Password = "only-for-test"
	if _, e = a.handle("settings", Input{Config: cfg}); e != nil {
		t.Fatal(e)
	}
	a.cycle()
	s, _ = a.get(id)
	if s.Episodes[9].Status != "verifying" || calls.Load() != 1 {
		t.Fatal("add failed", s.Episodes[9], a.problem, a.version)
	}
	a.db.Close()
	content, _ := os.ReadFile(filepath.Join(dir, "tracker.db"))
	if bytes.Contains(content, []byte("secrettest")) || bytes.Contains(content, []byte("only-for-test")) {
		t.Fatal("plaintext DB")
	}
	a, e = openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	a.cycle()
	s, _ = a.get(id)
	if s.Episodes[9].Progress != 0.5 {
		t.Fatal("recovery", s.Episodes[9])
	}
	complete.Store(true)
	for i := 0; i < 10; i++ {
		a.cycle()
	}
	s, _ = a.get(id)
	if s.Episodes[9].Status != "done" || calls.Load() != 1 {
		t.Fatal("duplicate", calls.Load())
	}
	if _, e = a.handle("action", Input{ID: id, Revision: s.Revision, Action: "archived"}); e != nil {
		t.Fatal(e)
	}
	s, _ = a.get(id)
	if s.State != "archived" || s.Episodes[9].Status != "done" {
		t.Fatal(s)
	}
}
func TestGapsAndSeason(t *testing.T) {
	s := Show{Rule: Rule{Quarter: "2026-10", Start: 9, Total: 11}, State: "active", Quarters: []string{"2026-10"}, Episodes: map[int]*Episode{}}
	s.roll("2027-01")
	s.roll("2027-01")
	if len(s.Quarters) != 2 || season(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)) != "2027-01" {
		t.Fatal("rollover")
	}
	a, _ := parseFeed([]byte(rss(11, 9)), s.Rule)
	if s.discover(a, false) != 2 {
		t.Fatal(a)
	}
	for _, v := range s.Episodes {
		v.Status = "done"
	}
	s.finish()
	if s.State == "done" {
		t.Fatal("premature")
	}
	b, _ := parseFeed([]byte(rss(10, 11, 9)), s.Rule)
	if s.discover(b, false) != 1 {
		t.Fatal("missing gap")
	}
	s.Episodes[10].Status = "done"
	s.finish()
	if s.State != "done" {
		t.Fatal("finish")
	}
}
func TestGuardrails(t *testing.T) {
	for _, v := range []string{"..", "COM1", "abc/def", "aux.txt", "C:\\outside", "bad."} {
		if validFolder(v) {
			t.Fatal(v)
		}
	}
	if _, e := fetch(externalClient(), "http://127.0.0.1/"); e == nil {
		t.Fatal("local accepted")
	}
	items, e := parseFeed([]byte(strings.Replace(rss(1, 1), "000000001", "000000002", 1)), Rule{})
	if e != nil || len(items) != 2 || items[0].Reason == "" {
		t.Fatal(items, e)
	}
	s := Show{Rule: Rule{Start: 1}, Episodes: map[int]*Episode{}}
	items, _ = parseFeed([]byte(rss(1, 2, 3, 4, 5, 6)), Rule{})
	if s.discover(items, false) != 0 || s.Error == "" {
		t.Fatal("bulk")
	}
}
