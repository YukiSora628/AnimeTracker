package tracker

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func kindFeed(titles ...string) []byte {
	data := `<rss version="2.0"><channel><title>测试</title>`
	for i, title := range titles {
		data += fmt.Sprintf(`<item><title><![CDATA[%s]]></title><enclosure type="application/x-bittorrent" url="magnet:?xt=urn:btih:%040x" length="9"/></item>`, title, i+1)
	}
	return []byte(data + "</channel></rss>")
}

func movieFixture() *http.Client {
	const title = "【测试字幕组】★剧场版★[夏末列车！ / Natsu no Ressha!]"
	payload := kindFeed(title+"[1080p][繁体][v2]", title+"[1080p][简体][v2]", title+"[1080p][繁体]", title+"[<ep>][1080p][简体]")
	return &http.Client{Transport: stub(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
	})}
}

func TestMovieChoice(t *testing.T) {
	a := versionApp(t, 1)
	a.remote = movieFixture()
	r := Rule{Name: "测试", Folder: "测试", Quarter: "2026-10", Source: "https://example.org/movie", Kind: "auto", ResolvedKind: "tv", Start: 5, Total: 12, Offset: 3}
	x, err := a.handle("preview", Input{Rule: r})
	if err != nil {
		t.Fatal(err)
	}
	p := x.(map[string]any)
	groups := p["groups"].([]*previewGroup)
	if p["kind"] != "movie" || p["mixed"] != false || p["start"] != 1 || len(groups) != 1 || groups[0].Num != 1 || len(groups[0].Versions) != 4 || groups[0].Selected != 1 || groups[0].Recommended != 1 {
		t.Fatalf("unexpected preview %+v", p)
	}
	id, e := a.handle("save", Input{Preview: p["key"].(string), Choices: map[int]int{1: 2}, Rule: Rule{Start: 8}})
	if e != nil {
		t.Fatal(e)
	}
	a.refresh(id.(string))
	s, e := a.get(id.(string))
	if e != nil || s.Kind != "auto" || s.ResolvedKind != "movie" || s.Start != 1 || s.Offset != 0 || s.Total != 1 || len(s.Episodes) != 1 || s.Episodes[1].Title != groups[0].Versions[2].Title {
		t.Fatal(s, e)
	}
	x, e = a.handle("preview", Input{ID: s.ID, Revision: s.Revision, Rule: r})
	if e != nil || x.(map[string]any)["groups"].([]*previewGroup)[0].Selected != 2 {
		t.Fatal("lost movie selection", e)
	}
	s.Episodes[1].Status = "done"
	s.finish()
	if s.State != "done" {
		t.Fatal("movie did not finish")
	}
	r.Language = "简中"
	x, e = a.handle("preview", Input{Rule: r})
	if e != nil || len(x.(map[string]any)["groups"].([]*previewGroup)[0].Versions) != 2 {
		t.Fatal("movie language", e)
	}
}

func TestContentKinds(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
		titles     []string
		nums       string
	}{
		{"auto", "tv", []string{"天空 [01]", "天空 OVA", "天空 剧场版"}, "1"},
		{"auto", "movie", []string{"天空 劇場版", "天空 Movie PV", "天空 劇場版 预告", "天空 剧场版 合集"}, "1"},
		{"auto", "special", []string{"天空 [OVA01]", "天空 [OVA02]", "天空 [OVA03] NCOP"}, "21"},
		{"auto", "special", []string{"天空 特別篇"}, "1"},
		{"auto", "special", []string{"天空 SP 02", "天空 SP 01v2"}, "21"},
		{"auto", "special", []string{"天空 OAD [01]", "天空 OAD [02]"}, "21"},
		{"tv", "tv", []string{"天空 剧场版 [01]", "天空 SP", "天空 [02]"}, "2"},
		{"movie", "movie", []string{"天空 [1080p]", "天空 [01-12]", "天空 预告", "天空 [02]"}, "1"},
		{"special", "special", []string{"天空 [1080p]"}, "1"},
		{"special", "special", []string{"天空 [05]", "天空 OVA01", "天空 OVA02"}, "21"},
		{"auto", "tv", []string{"天空 [1080p]", "天空 剧场版 PV"}, ""},
	} {
		r := Rule{Kind: tc.mode}
		items, err := readFeed(kindFeed(tc.titles...), &r)
		nums := ""
		for _, it := range items {
			if it.candidate() {
				nums += fmt.Sprint(it.Num)
			}
		}
		if err != nil || r.ResolvedKind != tc.want || nums != tc.nums || mixed(items) {
			t.Errorf("%v got %q %s %+v %v", tc, r.ResolvedKind, nums, items, err)
		}
	}
	items, err := parseFeed(kindFeed("天空 OVA"), Rule{Kind: "auto", ResolvedKind: "tv"})
	if err != nil || items[0].candidate() {
		t.Fatal("TV changed kind on refresh")
	}
	items, err = parseFeed(kindFeed("[甲] 剧场版 天空 [v2]", "[乙] 剧场版 天空"), Rule{Kind: "auto"})
	if err != nil || !mixed(items) {
		t.Fatal("group mismatch ignored")
	}
	if _, err = parseFeed(kindFeed("天空"), Rule{Kind: "invalid"}); err == nil {
		t.Fatal("accepted unknown kind")
	}
}

func TestMovieLocalFile(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"天空.mkv", "天空 PV.mp4"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path, err := resolveVideoForRule(root, "", 1, Rule{Kind: "auto", ResolvedKind: "movie"})
	if err != nil || filepath.Base(path) != "天空.mkv" {
		t.Fatal(path, err)
	}
}
