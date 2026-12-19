package main

import (
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Local UI fixture. No scheduler or qB client is started.
func TestPreviewBrowserFixture(t *testing.T) {
	if os.Getenv("ANIMETRACKER_PREVIEW_QA") != "1" {
		t.Skip("manual browser test")
	}
	a := versionApp(t, 6)
	if os.Getenv("ANIMETRACKER_SEASON_FILTER_QA") == "1" {
		// An old movie has both its release quarter and the quarter it
		// was downloaded in, as stored by versions through 0.5.1.
		for _, row := range []struct{ name, quarter, kind, state string }{
			{"夏末列车", "2026-01", kindMovie, "done"},
			{"星屑邮局", "2026-10", kindTV, "done"},
			{"天文部", "2026-10", kindTV, "active"},
			{"夏末列车 第二季", "2027-04", kindTV, "paused"},
			{"夏末列车 OVA", "2025-07", kindSpecial, "archived"},
			{"夏末列车 旧版", "2024-01", kindTV, "removed"},
		} {
			s := Show{ID: uid(), Rule: Rule{Name: row.name, Quarter: row.quarter, Kind: kindAuto, ResolvedKind: row.kind, Start: 1, Total: 1},
				State: row.state, Quarters: []string{row.quarter}, Highest: 1, Episodes: map[int]*Episode{1: {Num: 1, Status: "done"}}}
			if row.kind == kindMovie {
				s.Quarters = append(s.Quarters, "2026-10")
			}
			if row.state == "active" {
				s.Total = 12
			}
			if err := a.put(&s); err != nil {
				t.Fatal(err)
			}
		}
	}
	if os.Getenv("ANIMETRACKER_QUARTER_QA") == "1" {
		a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
			var body string
			switch r.URL.Path {
			case "/Home/Search":
				body = `<ul class="an-ul"><li><a href="/Home/Bangumi/123"><div class="an-text">夏末列车</div></a></li></ul>`
			case "/RSS/Bangumi":
				body = rss(1, 2)
			default:
				date := map[string]string{"/Home/Bangumi/123": "8/23/1998", "/Home/Bangumi/456": "1/16/2026"}[r.URL.Path]
				body = `<p class="bangumi-title">夏末列车</p><p class="bangumi-info">放送开始：` + date + `</p><p class="bangumi-info">总集数：12</p>
				<ul><li><a class="subgroup-name" data-anchor="#7">南风组</a><span class="date">10/3/2026</span></li><li><a class="subgroup-name" data-anchor="#8">夏末组</a></li></ul>`
			}
			return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
	}
	if os.Getenv("ANIMETRACKER_MOVIE_QA") == "1" {
		a.remote = movieFixture()
	}
	if os.Getenv("ANIMETRACKER_MIKAN_QA") == "1" {
		a.remote = externalClient()
	}
	if os.Getenv("ANIMETRACKER_LIBRARY_QA") == "1" {
		s := libraryFixture(t, a)
		items, err := parseFeed([]byte(rss(1, 2, 3, 4, 5, 6, 7, 8, 9, 10)), s.Rule)
		if err != nil {
			t.Fatal(err)
		}
		s.Items = items
		if err := a.put(s); err != nil {
			t.Fatal(err)
		}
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
