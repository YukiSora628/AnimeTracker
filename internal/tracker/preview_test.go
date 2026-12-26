package tracker

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"animetracker/internal/media"
)

func TestScriptFilter(t *testing.T) {
	for tag, want := range map[string]string{
		"简日双语内嵌": "简中", "内封簡體中文": "简中", "GB_JP": "简中", "CHS_JPN": "简中", "zh-Hans": "简中", "SC": "简中", "GB2312": "简中",
		"繁日雙語": "繁中", "粤日双语+内封繁体中文字幕": "繁中", "CHT_JP": "繁中", "BIG5": "繁中", "zh_TW": "繁中",
		"双语": "", "雙語": "", "DISC": "", "1 GB": "", "1.5 GB": "", "繁体 1.2 GB": "繁中", "简易版": "", "日英双语": "",
		"简繁日三语": "简繁", "繁簡": "简繁", "CHS_CHT": "简繁", "GB_BIG5": "简繁",
	} {
		title := "[组] 夏末列车 [01] [1080p] [" + tag + "]"
		if got := media.SubtitleLabel(title); got != want {
			t.Errorf("%s got %q want %q", tag, got, want)
		}
		for _, language := range []string{"简中", "繁中", ""} {
			_, reason := parseTitle(title, Rule{Language: language})
			if (reason == "") != (language == "" || want == language || want == "简繁") {
				t.Errorf("%s %s: %s", tag, language, reason)
			}
		}
	}
}

func TestVersionsBeforeEpisode(t *testing.T) {
	items := []Item{
		{Title: "[组] 夏末列车 [1080p] [CHS] [08]", Num: 8},
		{Title: "[组] 夏末列车 [720p] [简繁] [08]", Num: 8},
	}
	if mixed(items) {
		t.Fatal("different versions mistaken for different shows")
	}
	items[1].Title = "[另一组] 夏末列车 [720p] [简繁] [08]"
	if !mixed(items) {
		t.Fatal("subtitle group ignored")
	}
}

func versionRSS(count int) string {
	data := `<rss version="2.0"><channel><title>测试</title>`
	for n := count; n > 0; n-- {
		for i, tag := range []string{"简繁日三语 MKV", "繁日雙語 MP4", "简日双语 MP4", "双语 MKV"} {
			data += fmt.Sprintf(`<item><title>[组] 夏末列车 [%02d] [1080p] [%s]</title><enclosure type="application/x-bittorrent" url="magnet:?xt=urn:btih:%040x" length="9"/></item>`, n, tag, 4*n+i)
		}
	}
	return data + "</channel></rss>"
}

func versionApp(t *testing.T, count int) *App {
	t.Helper()
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Close() })
	payload := versionRSS(count)
	a.remote = &http.Client{Transport: stub(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	return a
}

func TestPreviewVersionsAndSave(t *testing.T) {
	a := versionApp(t, 6)
	rule := Rule{Name: "夏末列车", Folder: "夏末列车", Quarter: "2026-10", Source: "https://example.org/rss", Language: "简中"}
	x, err := a.handle("preview", Input{Rule: rule})
	if err != nil {
		t.Fatal(err)
	}
	p := x.(map[string]any)
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "magnet:") || p["mixed"] != false || p["start"] != 1 || len(p["excluded"].([]Item)) != 12 {
		t.Fatal(string(raw))
	}
	groups := p["groups"].([]*previewGroup)
	if len(groups) != 6 || groups[0].Num != 6 || groups[0].Selected != 2 {
		t.Fatal(string(raw))
	}
	i := Input{Preview: p["key"].(string), Choices: map[int]int{}, Confirm: true}
	for _, g := range groups {
		if len(g.Versions) != 2 {
			t.Fatal(g)
		}
		i.Choices[g.Num] = g.Selected
	}
	for _, idx := range []int{-1, 1, 4, 24} {
		i.Choices[6] = idx
		if _, e := a.handle("save", i); e == nil {
			t.Fatal("accepted invalid index", idx)
		}
	}
	delete(i.Choices, 6)
	if _, e := a.handle("save", i); e == nil {
		t.Fatal("missing choice")
	}
	i.Choices[6] = 0
	i.Confirm = false
	if _, e := a.handle("save", i); e == nil || !strings.Contains(e.Error(), "超过 5 集") {
		t.Fatal("bulk guard", e)
	}
	i.Confirm = true
	id, e := a.handle("save", i)
	if e != nil {
		t.Fatal(e)
	}
	s, e := a.get(id.(string))
	if e != nil || s.Start != 1 || len(s.Episodes) != 6 || s.Highest != 6 {
		t.Fatal(s, e)
	}
	for n, j := range i.Choices {
		ep := s.Episodes[n]
		if ep == nil || ep.Title != s.Items[j].Title || ep.Link != s.Items[j].Link || ep.Status != "queued" {
			t.Fatal(n, ep)
		}
	}
	x, e = a.handle("preview", Input{ID: s.ID, Revision: s.Revision, Rule: rule})
	if e != nil || x.(map[string]any)["groups"].([]*previewGroup)[0].Selected != 0 {
		t.Fatal("lost previous choice", e)
	}
	s.Episodes[6].Status = "done"
	i.Choices[6] = 2
	i.Choices[5] = 4
	if e := (Preview{Items: s.Items}).apply(s, i); e != nil || s.Episodes[6].Status != "done" || s.Episodes[6].Link != s.Items[0].Link || s.Episodes[5].Link != s.Items[4].Link {
		t.Fatal("reselect", e)
	}
}

func TestPreviewMixedAndBackfill(t *testing.T) {
	items, err := parseFeed([]byte(versionRSS(2)), Rule{Language: "简中"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Show{Rule: Rule{Start: 2}, Episodes: map[int]*Episode{}}
	i := Input{Choices: map[int]int{2: 0, 1: 6}, Backfill: []int{1}}
	p := Preview{Items: items}
	if err := p.apply(s, i); err != nil || len(s.Episodes) != 2 {
		t.Fatal(err, s)
	}
	s.Episodes = map[int]*Episode{}
	items[0].Title = "[另一组] 另一部 [02]"
	if p.apply(s, i) == nil || len(s.Episodes) > 0 {
		t.Fatal("mixed source")
	}
	i.Pause = true
	if p.apply(s, i) != nil || len(s.Episodes) > 0 {
		t.Fatal("mixed save paused")
	}
}
