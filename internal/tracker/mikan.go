package tracker

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
)

const mikanOrigin = "https://mikanani.kas.pub"

type mikanScope struct {
	bangumi, subgroup uint32
}

// The RSS channel may link to a different Mikan mirror. Only trust the
// single-group endpoint when both ends identify the same two positive IDs.
func singleGroupScope(raw string) (mikanScope, bool) {
	u := mikanFeedURL(raw)
	if u == nil {
		return mikanScope{}, false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 2 {
		return mikanScope{}, false
	}
	var scope mikanScope
	for key, values := range query {
		if len(values) != 1 {
			return mikanScope{}, false
		}
		switch strings.ToLower(key) {
		case "bangumiid":
			scope.bangumi = mikanNumber(values[0])
		case "subgroupid":
			scope.subgroup = mikanNumber(values[0])
		}
	}
	return scope, scope.bangumi != 0 && scope.subgroup != 0
}

type mikanSeries struct {
	ID    uint32
	Title string
}
type mikanGroup struct {
	Name, Updated, Source string
}
type mikanGroupResult struct {
	Premiere, Quarter string
	Total             int
	Groups            []mikanGroup
}

// Read only the title cards or the subtitle group index. The episode tables
// following them can be very large, especially on older series pages.
func mikanIndex(client *http.Client, path, marker string) (*goquery.Document, error) {
	res, err := client.Get(mikanOrigin + path)
	if err != nil {
		return nil, errors.New("无法连接蜜柑，请稍后重试或手动粘贴 RSS 地址")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound && strings.HasPrefix(path, "/Home/Bangumi/") {
		return nil, errors.New("蜜柑的这部番详情页暂时不可用（404），请重选番剧或手动粘贴单组 RSS 地址")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("蜜柑返回 HTTP %d，请稍后重试或手动粘贴 RSS 地址", res.StatusCode)
	}
	const limit = 1 << 20
	scanner := bufio.NewScanner(io.LimitReader(res.Body, limit+1))
	scanner.Buffer(nil, limit)
	var buf bytes.Buffer
	found := false
	for scanner.Scan() {
		line := scanner.Text()
		buf.WriteString(line)
		buf.WriteByte('\n')
		found = found || strings.Contains(line, marker)
		if (found && strings.Contains(line, "</ul>")) || strings.Contains(line, `class="episode-table"`) {
			break
		}
	}
	if scanner.Err() != nil || buf.Len() > limit {
		return nil, errors.New("蜜柑页面读取不完整，请重试")
	}
	return goquery.NewDocumentFromReader(&buf)
}

func mikanNumber(s string) uint32 {
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}

func searchMikan(client *http.Client, query string) ([]mikanSeries, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > 100 || strings.Contains(query, "://") {
		return nil, errors.New("请输入 1 到 100 个字的番名，订阅链接请填在 RSS 地址栏")
	}
	doc, err := mikanIndex(client, "/Home/Search?searchstr="+url.QueryEscape(query), "an-ul")
	if err != nil {
		return nil, err
	}
	out := []mikanSeries{}
	seen := map[uint32]bool{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, e := url.Parse(a.AttrOr("href", ""))
		if e != nil || !strings.HasPrefix(href.Path, "/Home/Bangumi/") {
			return
		}
		id := mikanNumber(strings.TrimPrefix(href.Path, "/Home/Bangumi/"))
		label := a.Find(".an-text").First()
		title := strings.TrimSpace(label.AttrOr("title", label.Text()))
		if id == 0 || seen[id] || title == "" {
			return
		}
		seen[id] = true
		out = append(out, mikanSeries{id, title})
	})
	if len(out) == 0 && doc.Find("#header-search, .an-ul, .episode-table").Length() == 0 {
		return nil, errors.New("蜜柑未返回可识别的搜索页，请稍后重试")
	}
	return out, nil
}

func mikanGroups(client *http.Client, id uint32) (*mikanGroupResult, error) {
	if id == 0 {
		return nil, errors.New("请先选择番剧")
	}
	doc, err := mikanIndex(client, fmt.Sprintf("/Home/Bangumi/%d", id), "subgroup-name")
	if err != nil {
		return nil, err
	}
	if link, ok := doc.Find(".bangumi-title a.mikan-rss").Attr("href"); ok {
		rss, e := url.Parse(link)
		if e != nil || mikanNumber(rss.Query().Get("bangumiId")) != id {
			return nil, errors.New("蜜柑返回的番剧与选择不符，请重新搜索")
		}
	}
	groups := []mikanGroup{}
	seen := map[uint32]bool{}
	doc.Find(".subgroup-name[data-anchor]").Each(func(_ int, el *goquery.Selection) {
		gid := mikanNumber(strings.TrimPrefix(el.AttrOr("data-anchor", ""), "#"))
		name := strings.TrimSpace(el.Text())
		if gid == 0 || seen[gid] || name == "" {
			return
		}
		seen[gid] = true
		updated := ""
		date := strings.TrimSpace(el.Closest("li").Find(".date").First().Text())
		if d, e := time.Parse("1/2/2006", date); e == nil {
			updated = d.Format("2006-01-02")
		}
		// Build only public, single-series and single-group feeds from numeric IDs.
		source := fmt.Sprintf("%s/RSS/Bangumi?bangumiId=%d&subgroupid=%d", mikanOrigin, id, gid)
		groups = append(groups, mikanGroup{name, updated, source})
	})
	if len(groups) == 0 && doc.Find(".bangumi-title").Length() == 0 {
		return nil, errors.New("暂时无法读取蜜柑的字幕组列表，请重试")
	}
	info := catalogSummary(doc)
	return &mikanGroupResult{Total: info.Total, Premiere: info.Premiere, Quarter: info.Quarter, Groups: groups}, nil
}
