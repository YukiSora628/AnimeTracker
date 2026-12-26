package tracker

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"animetracker/internal/cloud"
)

type localTestStore struct{ file string }

func (s *localTestStore) Put(ctx context.Context, key, path string) error {
	if !strings.HasPrefix(key, "animetracker/") {
		return os.ErrInvalid
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(s.file, b, 0600)
}
func (s *localTestStore) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	return os.Open(s.file)
}
func (s *localTestStore) Verify(ctx context.Context, key string, want *cloud.Receipt) error {
	got, err := cloud.Fingerprint(ctx, s.file)
	if err != nil || got.CRC64 != want.CRC64 || got.Size != want.Size {
		return os.ErrInvalid
	}
	return nil
}
func serverFixture(t *testing.T, store cloud.Store) (*App, *Show) {
	t.Helper()
	a := versionApp(t, 1)
	root := t.TempDir()
	folder := filepath.Join(root, "episode")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	a.host = "127.0.0.1:17893"
	a.token = uid()
	a.server = &serverMode{qb: Settings{Root: root}, store: store, spaceOK: func() bool { return true }, wake: make(chan struct{}, 1)}
	s := &Show{ID: uid(), Rule: Rule{Kind: kindMovie, Quarter: "2026-01", Name: "视频测试", Start: 1, Total: 1, Folder: folder}, State: "done", Highest: 1, Episodes: map[int]*Episode{1: {Num: 1, Status: "done", Hash: strings.Repeat("a", 40), Content: filepath.Join(folder, "example.mp4")}}}
	if err := a.put(s); err != nil {
		t.Fatal(err)
	}
	return a, s
}
func checkStream(t *testing.T, a *App, s *Show) {
	t.Helper()
	handler := a.serverHandler("isolated-media-test")
	var cookie *http.Cookie
	request := func(method, path, body, origin string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+a.host+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		if method == "GET" {
			r.Header.Set("Range", "bytes=4-7")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s returned %d, want %d", path, w.Code, want)
		}
		return w
	}
	origin := "http://" + a.host
	url := "/api/media/" + s.ID + "/1"
	request("POST", "/api/v1/state", "{}", origin, 401)
	request("GET", url, "", origin, 401)
	request("POST", "/api/v1/login", "{}", "https://example.org", 403)
	w := request("POST", "/api/v1/login", `{"Password":"isolated-media-test"}`, origin, 200)
	cookie = w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie")
	}
	request("POST", "/api/v1/quit", "{}", origin, 422)
	request("POST", "/api/v1/settings", "{}", "https://example.org", 403)
	request("GET", "/api/media/"+s.ID+"/99", "", origin, 404)
	w = request("GET", url, "", origin, 206)
	if w.Body.String() != "ftyp" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatal("bad MP4 range")
	}
	request("POST", "/api/v1/logout", "{}", origin, 200)
	request("GET", url, "", origin, 401)
}
func TestServerSessionAndStream(t *testing.T) {
	b := &localTestStore{file: filepath.Join(t.TempDir(), "oss.mp4")}
	a, s := serverFixture(t, b)
	s.Episodes[1].Cloud = "ready"
	if err := a.put(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.file, []byte("0000ftyp0000"), 0600); err != nil {
		t.Fatal(err)
	}
	checkStream(t, a, s)
}
func TestServerRejectsUnrelatedFile(t *testing.T) {
	b := &localTestStore{file: filepath.Join(t.TempDir(), "oss.mp4")}
	a, s := serverFixture(t, b)
	s.Episodes[1].Content = filepath.Join(t.TempDir(), "outside.mp4")
	if err := os.WriteFile(s.Episodes[1].Content, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.put(s); err != nil {
		t.Fatal(err)
	}
	if !a.uploadNext(t.Context()) || a.uploadNext(t.Context()) {
		t.Fatal("retry delay")
	}
	updated, _ := a.get(s.ID)
	if updated.Episodes[1].Cloud != "failed" || updated.State != "done" {
		t.Fatal("bad status")
	}
	if _, err := os.Stat(b.file); !os.IsNotExist(err) {
		t.Fatal("unexpected upload")
	}
}
