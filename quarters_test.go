package main

import (
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestQuarterValidation(t *testing.T) {
	for _, year := range []string{"1000", "1998", "2026", "2101", "9999"} {
		for _, month := range []string{"01", "04", "07", "10"} {
			if !quarterPattern.MatchString(year + "-" + month) {
				t.Fatal(year, month)
			}
		}
	}
	for _, q := range []string{"0000-01", "2004-02", "2027-13", "2030-1", "98-10", "20301-10", "../2026-01"} {
		if quarterPattern.MatchString(q) {
			t.Fatal("invalid quarter", q)
		}
	}
}
func TestOlderAndFutureSubscription(t *testing.T) {
	dir := t.TempDir()
	a, e := openApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	a.cfg.Root = dir
	a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(rss(1, 2, 3)))}, nil
	})}
	now := season(time.Now())
	for _, q := range []string{"1998-04", "2101-07"} {
		r := Rule{Name: "旧番测试", Source: "https://example.org/" + q, Folder: "测试", Quarter: q}
		result, e := a.handle("preview", Input{Rule: r})
		if e != nil {
			t.Fatal(e)
		}
		p := result.(map[string]any)
		if p["path"] != filepath.Join(dir, q[:4]+"年"+q[5:]+"月", "测试") || p["start"] != 1 {
			t.Fatal("preview", p)
		}
		id, e := a.handle("save", Input{Preview: p["key"].(string)})
		if e != nil {
			t.Fatal(e)
		}
		s, e := a.get(id.(string))
		if e != nil {
			t.Fatal(e)
		}
		s.roll(now)
		want := []string{q}
		if q < now {
			want = append(want, now)
		}
		if !slices.Equal(s.Quarters, want) || s.Quarter != q || s.Folder != p["path"] || len(s.Episodes) != 3 {
			t.Fatal(q, s.Quarters, s.Folder, len(s.Episodes))
		}
	}
}
func TestActiveQuarterHistory(t *testing.T) {
	s := Show{Rule: Rule{Quarter: "2024-10"}, Quarters: []string{"2024-10"}, State: "active"}
	s.roll("2025-07")
	if !slices.Equal(s.Quarters, []string{"2024-10", "2025-01", "2025-04", "2025-07"}) {
		t.Fatal(s.Quarters)
	}
	s.State = "paused"
	s.joinCurrent("2026-07")
	if len(s.Quarters) != 4 {
		t.Fatal(s.Quarters)
	}
	s.State = "active"
	s.joinCurrent("2026-10")
	s.roll("2026-10")
	if len(s.Quarters) != 5 || s.Quarters[4] != "2026-10" {
		t.Fatal(s.Quarters)
	}
}
