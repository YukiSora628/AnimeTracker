package tracker

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

const testGroupURL = "https://mikanani.kas.pub/RSS/Bangumi?bangumiId=123&subgroupid=45"

func aliasFeed(channel string) []byte {
	body := rss(1, 2, 3, 4, 5, 6)
	body = strings.Replace(body, "<channel>", "<channel><link>"+strings.ReplaceAll(channel, "&", "&amp;")+"</link>", 1)
	body = strings.Replace(body, "夏末列车", "夏末 列车！", 1)
	body = strings.ReplaceAll(body, "夏末列车", "Natsu no Ressha / 夏末列车")
	return []byte(body)
}

func TestSingleGroupAliasPreviewAndResume(t *testing.T) {
	a := versionApp(t, 1)
	body := aliasFeed("http://mikanani.me/RSS/Bangumi?subgroupId=45&bangumiId=123")
	a.remote = &http.Client{Transport: stub(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}
	rule := Rule{Name: "夏末列车", Source: testGroupURL, Folder: "夏末列车", Quarter: "2026-10", Language: "简中", Total: 6, Start: 1}
	old := &Show{ID: uid(), Rule: rule, Revision: 1, State: "paused", Error: "检测到多个番名或字幕组", Episodes: map[int]*Episode{}}
	if e := a.put(old); e != nil {
		t.Fatal(e)
	}
	rule.Source = ""
	result, e := a.handle("preview", Input{ID: old.ID, Revision: old.Revision, Rule: rule})
	if e != nil {
		t.Fatal(e)
	}
	p := result.(map[string]any)
	if p["mixed"] != false || len(p["groups"].([]*previewGroup)) != 6 {
		t.Fatal("aliases rejected")
	}
	save := Input{Preview: p["key"].(string)}
	if _, e = a.handle("save", save); e == nil || !strings.Contains(e.Error(), "超过 5 集") {
		t.Fatal("bulk confirmation bypassed", e)
	}
	save.Confirm = true
	id, e := a.handle("save", save)
	if e != nil || id != old.ID {
		t.Fatal("resume", e)
	}
	a.refresh(old.ID)
	s, e := a.get(old.ID)
	if e != nil || s.State != "active" || s.Error != "" || s.Source != testGroupURL || len(s.Episodes) != 6 || s.Highest != 6 {
		t.Fatal("refresh", e)
	}
	for _, ep := range s.Episodes {
		if ep.Status != "queued" {
			t.Fatal(ep.Status)
		}
	}
}

func TestMixedGuardForUnverifiedFeeds(t *testing.T) {
	for _, raw := range []string{"", "https://example.org/RSS/Bangumi?bangumiId=123&subgroupid=45",
		"https://mikanani.me.example.org/RSS/Bangumi?bangumiId=123&subgroupid=45",
		"https://mikanani.me/RSS/Classic?bangumiId=123&subgroupid=45",
		"https://mikanani.me/RSS/Bangumi?bangumiId=123", testGroupURL + "&subgroupid=83",
		testGroupURL + "&extra=1", strings.Replace(testGroupURL, "=45", "=0", 1),
		strings.Replace(testGroupURL, "=45", "=1,2", 1)} {
		for _, pair := range [][2]string{{raw, testGroupURL}, {testGroupURL, raw}} {
			items, e := parseFeed(aliasFeed(pair[1]), Rule{Source: pair[0]})
			if e != nil || !mixed(items) {
				t.Errorf("unverified pair %v: %v", pair, e)
			}
		}
	}
	for _, channel := range []string{strings.Replace(testGroupURL, "=45", "=46", 1), strings.Replace(testGroupURL, "=123", "=124", 1)} {
		if _, e := parseFeed(aliasFeed(channel), Rule{Source: testGroupURL}); e == nil {
			t.Fatal("mismatched scope accepted", channel)
		}
	}
}

func TestSingleGroupStillFiltersEpisodes(t *testing.T) {
	r := Rule{Source: testGroupURL, Start: 2, Total: 4, Language: "简中", Quality: "1080p"}
	data := strings.Replace(string(aliasFeed(testGroupURL)), "[02] [1080p] [CHS]", "[02] [1080p] [CHT]", 1)
	data = strings.Replace(data, "[03] [1080p]", "[03] [720p]", 1)
	items, e := parseFeed([]byte(data), r)
	if e != nil {
		t.Fatal(e)
	}
	s := Show{Rule: r, Episodes: map[int]*Episode{}}
	if s.discover(items, false) != 1 || s.Episodes[4] == nil || s.discover(items, false) != 0 {
		t.Fatal("filters or dedup failed")
	}
}
