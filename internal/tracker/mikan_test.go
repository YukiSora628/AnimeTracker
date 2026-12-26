package tracker

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestMikanSearchAndPreview(t *testing.T) {
	a := versionApp(t, 1)
	calls := 0
	a.remote = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "mikanani.kas.pub" {
			t.Fatal(r.URL)
		}
		var body string
		switch r.URL.Path {
		case "/Home/Search":
			if r.URL.Query().Get("searchstr") != "夏末 & 列车" || len(r.URL.Query()) != 1 {
				t.Fatal("query", r.URL)
			}
			body = `<ul class="an-ul">
            <li><a href="/Home/Bangumi/123"><div class="an-text" title="夏末列车">...</div></a></li>
            <li><a href="/Home/Bangumi/123"><div class="an-text">重复</div></a></li>
            <li><a href="/Home/Bangumi/456"><div class="an-text">夏末列车 第二季</div></a></li>
            <li><a href="/Home/Bangumi/xyz"><div class="an-text">无效</div></a></li>
            </ul>`
		case "/Home/Bangumi/456":
			body = `<p class="bangumi-title">夏末列车 第二季<a class="mikan-rss" href="/RSS/Bangumi?bangumiId=456"></a></p>
            <p class="bangumi-info">总集数：12 集</p>
            <p class="bangumi-info">放送开始：1/16/2026</p>
            <ul><li><a class="subgroup-name" data-anchor="#7">南风 &amp; 测试组</a><span class="date">4/3/2026</span></li>
            <li><a class="subgroup-name" data-anchor="#9">夏末组</a></li>
            <li><a class="subgroup-name" data-anchor="#7">重复项</a></li>
            <li><a class="subgroup-name" data-anchor="#0">全部</a></li>
            <li><a class="subgroup-name" data-anchor="#3&amp;token=secret">无效</a></li></ul>`
		case "/RSS/Bangumi":
			if r.URL.RawQuery != "bangumiId=456&subgroupid=9" {
				t.Fatal("wrong subscription", r.URL)
			}
			body = rss(1, 2)
		default:
			t.Fatal("unexpected path", r.URL)
		}
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, bad := range []string{"  ", strings.Repeat("番", 101), "https://example.org/private"} {
		if _, e := searchMikan(a.remote, bad); e == nil {
			t.Fatal("invalid query")
		}
	}
	if _, e := mikanGroups(a.remote, 0); e == nil || calls != 0 {
		t.Fatal("invalid id")
	}
	x, e := a.handle("mikan-search", Input{Rule: Rule{Name: " 夏末 & 列车 "}})
	if e != nil {
		t.Fatal(e)
	}
	hits := x.([]mikanSeries)
	if len(hits) != 2 || hits[0].Title != "夏末列车" || hits[1].ID != 456 {
		t.Fatal(hits)
	}
	y, e := a.handle("mikan-groups", Input{BangumiID: hits[1].ID})
	if e != nil {
		t.Fatal(e)
	}
	result := y.(*mikanGroupResult)
	if result.Total != 12 || result.Quarter != "2026-01" || result.Premiere != "2026-01-16" {
		t.Fatalf("wrong metadata: %+v", result)
	}
	groups := result.Groups
	if len(groups) != 2 || groups[0].Name != "南风 & 测试组" || groups[0].Updated != "2026-04-03" || groups[1].Name != "夏末组" {
		t.Fatal(groups)
	}
	rule := Rule{Name: hits[1].Title, Folder: "夏末列车", Source: groups[1].Source, Quarter: "2026-04"}
	p, e := a.handle("preview", Input{Rule: rule})
	if e != nil || len(p.(map[string]any)["groups"].([]*previewGroup)) != 2 || calls != 3 {
		t.Fatal(e, calls)
	}
	if rows, e := a.all(); e != nil || len(rows) != 0 {
		t.Fatal("preview saved data")
	}
	pasted, e := a.handle("mikan-groups", Input{Rule: Rule{Source: groups[1].Source + "&token=test"}})
	if e != nil || pasted.(*mikanGroupResult).Quarter != "2026-01" || calls != 4 {
		t.Fatal("pasted URL", e)
	}
	for _, source := range []string{"https://example.org/RSS/Bangumi?bangumiId=456", groups[1].Source + "&BangumiID=88"} {
		if _, err := a.handle("mikan-groups", Input{Rule: Rule{Source: source}}); err == nil || calls != 4 {
			t.Fatal("untrusted or ambiguous feed")
		}
	}
}
func TestMikanPremiere(t *testing.T) {
	for _, tc := range []struct{ field, date, quarter string }{
		{"放送开始：3/31/1998", "1998-03-31", "1998-01"},
		{"放送開始: 04/01/2024", "2024-04-01", "2024-04"},
		{"首播日期：2002年6月30日", "2002-06-30", "2002-04"},
		{"上映日期：2026-07-01", "2026-07-01", "2026-07"},
		{"放送日期：2026/09/30", "2026-09-30", "2026-07"},
		{"放送开始：10/3/2026", "2026-10-03", "2026-10"},
		{"上映时间：2030年12月", "2030-12", "2030-10"},
		{"放送开始：2/29/2023", "", ""},
		{"放送开始：1/1/0001", "", ""},
		{"放送开始：待定", "", ""},
		{"放送日期：星期五", "", ""},
		{"最后更新：12/20/2025", "", ""},
	} {
		info, _, err := parseCatalog(strings.NewReader(`<p class="bangumi-title">测试</p><p class="bangumi-info">` + tc.field + `</p><span class="date">10/12/2026</span>`))
		if err != nil || info.Quarter != tc.quarter || info.Premiere != tc.date {
			t.Errorf("%q got %+v %v", tc.field, info, err)
		}
	}
}
func TestMikanEmptyAndMismatch(t *testing.T) {
	body := `<input id="header-search"><div class="episode-table"></div>`
	c := &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if hits, e := searchMikan(c, "不存在"); e != nil || len(hits) != 0 {
		t.Fatal(hits, e)
	}
	body = `<p class="bangumi-title"><a class="mikan-rss" href="/RSS/Bangumi?bangumiId=22"></a></p>`
	if _, e := mikanGroups(c, 23); e == nil {
		t.Fatal("accepted wrong series")
	}
	if groups, e := mikanGroups(c, 22); e != nil || len(groups.Groups) != 0 || groups.Total != 0 {
		t.Fatal(groups, e)
	}
	for label, want := range map[string]int{"總集數: 24": 24, "总集数：未定": 0, "总集数：1000": 0, "总集数：0": 0} {
		body = `<p class="bangumi-title">示例</p><p class="bangumi-info">` + label + `</p>`
		if result, e := mikanGroups(c, 22); e != nil || result.Total != want {
			t.Fatal(label, result, e)
		}
	}
	body = `<html>unavailable</html>`
	if _, e := searchMikan(c, "测试"); e == nil {
		t.Fatal("unexpected HTML")
	}
}
func TestMikanLiveReadOnly(t *testing.T) {
	query := os.Getenv("ANIMETRACKER_TEST_MIKAN")
	if query == "" {
		t.Skip("optional public Mikan check")
	}
	c := externalClient()
	hits, e := searchMikan(c, query)
	if e != nil || len(hits) == 0 {
		t.Fatal("series", e)
	}
	result, e := mikanGroups(c, hits[0].ID)
	if e != nil || len(result.Groups) == 0 {
		t.Fatal("groups", e)
	}
	groups := result.Groups
	data, e := fetch(c, groups[0].Source)
	if e != nil {
		t.Fatal("rss", e)
	}
	items, e := parseFeed(data, Rule{})
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("series: %d, total: %d, premiere: %s, quarter: %s, groups: %d, RSS entries: %d", len(hits), result.Total, result.Premiere, result.Quarter, len(groups), len(items))
}
