package tracker

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func libraryFixture(t *testing.T, a *App) *Show {
	t.Helper()
	dir := t.TempDir()
	q := season(time.Now())
	s := &Show{Rule: Rule{Source: "https://mikanani.me/RSS/Bangumi?bangumiId=123456&subgroupid=1", Name: "夏末列车", Start: 1, Folder: dir, Quarter: q, Quality: "1080p", Language: "简中"}, Highest: 10, ID: uid(), Revision: 1, State: "active", Quarters: []string{q}, Episodes: map[int]*Episode{}, Checked: time.Now().Unix(), Success: time.Now().Unix()}
	for n := 1; n <= 10; n++ {
		title := fmt.Sprintf("[组][Sample Train][%02d][1080p][JPSC]", n)
		if e := os.WriteFile(filepath.Join(dir, title+".mp4"), []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
		s.Episodes[n] = &Episode{Num: n, Status: "done", Title: title, Actual: dir, Progress: 1}
	}
	if e := a.put(s); e != nil {
		t.Fatal(e)
	}
	a.openLocal = func(path string) error { return nil }
	return s
}

func TestMediaAndReopen(t *testing.T) {
	dir := t.TempDir()
	a, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	s := libraryFixture(t, a)
	i := Input{ID: s.ID, Num: 4, Rule: Rule{Folder: "C:\\Windows"}}
	opened := ""
	a.openLocal = func(path string) error { opened = path; return nil }
	if _, e := a.handle("play", i); e != nil || opened != filepath.Join(s.Folder, s.Episodes[4].Title+".mp4") {
		t.Fatal(e, opened)
	}
	after, _ := a.get(s.ID)
	if after.LastPlayed != 4 || after.Episodes[4].Watched || after.public().Episodes[4].Content != "" {
		t.Fatal("last played")
	}
	if _, e := a.handle("open-folder", i); e != nil || opened != s.Folder {
		t.Fatal(e, opened)
	}
	i.Watched = true
	if _, e := a.handle("watched", i); e != nil {
		t.Fatal(e)
	}
	a.openLocal = func(string) error { return errors.New("no association") }
	i.Num = 8
	if _, e := a.handle("play", i); e == nil {
		t.Fatal("shell failure")
	}
	if e = a.db.Close(); e != nil {
		t.Fatal(e)
	}
	b, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	after, e = b.get(s.ID)
	if e != nil || after.LastPlayed != 4 || !after.Episodes[4].Watched || after.Episodes[8].Watched {
		t.Fatal("progress lost", e)
	}
	i.Num, i.Watched = 4, false
	if _, e := b.handle("watched", i); e != nil {
		t.Fatal(e)
	}
	after, _ = b.get(s.ID)
	if after.Episodes[4].Watched {
		t.Fatal("undo")
	}
}

func TestMediaRejectsUnsafeOrUnclearTargets(t *testing.T) {
	a := versionApp(t, 1)
	s := libraryFixture(t, a)
	a.openLocal = func(string) error { t.Fatal("unexpected launch"); return nil }
	s.Episodes[1].Status = "downloading"
	s.Episodes[2].Content = filepath.Join(s.Folder, "other.exe")
	s.Episodes[3].Content = filepath.Join(t.TempDir(), "outside.mp4")
	s.Episodes[4].Content = filepath.Join(s.Folder, "missing.mp4")
	if e := a.put(s); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{s.Episodes[2].Content, s.Episodes[3].Content, filepath.Join(s.Folder, "other [05].mkv")} {
		if e := os.WriteFile(p, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, n := range []int{1, 2, 3, 4, 5, 11, -1} {
		if _, err := a.handle("play", Input{ID: s.ID, Num: n}); err == nil {
			t.Fatal(n)
		}
	}
	if _, err := a.handle("watched", Input{ID: s.ID, Num: 1, Watched: true}); err == nil {
		t.Fatal("incomplete")
	}
	if _, err := resolveVideo(s.Folder, "", 1, -5); err != nil {
		t.Fatal("offset", err)
	}
}

func TestCatalogAndCache(t *testing.T) {
	a := versionApp(t, 1)
	s := libraryFixture(t, a)
	if catalogPage(s.Source+"&token=secret") != "https://mikanani.me/Home/Bangumi/123456" {
		t.Fatal("public page")
	}
	for _, bad := range []string{"https://example.org/RSS/Bangumi?bangumiId=4", "https://mikanani.me/RSS/Bangumi?bangumiId=4/evil", "https://mikanani.me/RSS/Classic?bangumiId=4"} {
		if catalogPage(bad) != "" {
			t.Fatal(bad)
		}
	}
	calls := 0
	a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		calls++
		var body string
		switch r.URL.Path {
		case "/Home/Bangumi/123456":
			body = `<div class="bangumi-poster" style="background-image:url('/images/Bangumi/poster.jpg?width=400&amp;format=webp')"></div><p class="bangumi-title">测试</p><p class="bangumi-info">放送日期：星期六</p><p class="bangumi-info">总集数：12</p><p class="bangumi-info"><a href="https://bgm.tv/subject/123">链接</a></p>`
		case "/images/Bangumi/poster.jpg":
			body = "RIFF1234WEBPVP8 "
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for range 2 {
		info, e := a.catalog(Input{ID: s.ID})
		if e != nil || !strings.HasPrefix(info.Cover, "data:image/webp;base64,") || info.Total != 12 || info.Weekday != "周六" || info.Title != "测试" || info.Bangumi != "123" {
			t.Fatal(info, e)
		}
	}
	if calls != 2 {
		t.Fatal("cache miss", calls)
	}
}
