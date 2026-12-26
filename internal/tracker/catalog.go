package tracker

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type Catalog struct {
	Title, Weekday, Cover, Bangumi string
	Premiere, Quarter              string
	Total                          int
	Fetched                        int64
}

func mikanFeedURL(source string) *url.URL {
	u, err := url.Parse(source)
	if err != nil || !validURL(source) || !strings.EqualFold(u.Path, "/RSS/Bangumi") {
		return nil
	}
	switch strings.ToLower(u.Hostname()) {
	case "mikanani.kas.pub", "mikanani.me", "mikanime.tv", "mikanani.tv":
		return u
	}
	return nil
}

// Only the public numeric series ID is reused. Never forward an RSS query,
// subscriber token or subtitle group to the page or image server.
func catalogTarget(source string) (string, uint32) {
	u := mikanFeedURL(source)
	if u == nil {
		return "", 0
	}
	var id uint32
	for key, values := range u.Query() {
		if strings.EqualFold(key, "bangumiId") {
			if id != 0 || len(values) != 1 {
				return "", 0
			}
			id = mikanNumber(values[0])
			if id == 0 {
				return "", 0
			}
		}
	}
	return strings.ToLower(u.Hostname()), id
}
func catalogPage(source string) string {
	host, id := catalogTarget(source)
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("https://%s/Home/Bangumi/%d", host, id)
}
func catalogKey(source string) string {
	page := catalogPage(source)
	if page == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(page)))
}

var posterURL = regexp.MustCompile(`(?i)url\(\s*['"]?([^'")\s]+)`)
var bgmID = regexp.MustCompile(`^https?://(?:bgm\.tv|bangumi\.tv)/subject/([0-9]+)`)

func parseCatalog(reader io.Reader) (Catalog, string, error) {
	// The summary precedes the long list of releases.
	doc, err := goquery.NewDocumentFromReader(io.LimitReader(reader, 96<<10))
	if err != nil {
		return Catalog{}, "", err
	}
	info := catalogSummary(doc)
	poster := doc.Find(".bangumi-poster").First()
	src := poster.AttrOr("data-src", poster.AttrOr("src", ""))
	if m := posterURL.FindStringSubmatch(poster.AttrOr("style", "")); m != nil {
		src = m[1]
	}
	if info.Title == "" && src == "" {
		return Catalog{}, "", errors.New("未找到番剧资料")
	}
	return info, src, nil
}

// Mikan uses month/day/year. Keep the calendar date in its original timezone.
func premiereDate(value string) (string, string) {
	for _, layout := range []string{"1/2/2006", "2006-1-2", "2006/1/2", "2006年1月2日", "2006-1", "2006年1月"} {
		if d, err := time.Parse(layout, value); err == nil && d.Year() >= 1000 {
			if layout == "2006-1" || layout == "2006年1月" {
				return d.Format("2006-01"), season(d)
			}
			return d.Format("2006-01-02"), season(d)
		}
	}
	return "", ""
}

func catalogSummary(doc *goquery.Document) Catalog {
	info := Catalog{Title: strings.TrimSpace(doc.Find(".bangumi-title").First().Text())}
	doc.Find(".bangumi-info").Each(func(_ int, el *goquery.Selection) {
		key, value, _ := strings.Cut(strings.ReplaceAll(el.Text(), "：", ":"), ":")
		value = strings.TrimSpace(value)
		key = strings.TrimSpace(key)
		switch key {
		case "放送日期", "放送日期/时间", "放送日期/時間":
			if day, ok := strings.CutPrefix(value, "星期"); ok && len([]rune(day)) == 1 && strings.Contains("一二三四五六日天", day) {
				info.Weekday = "周" + day
				return
			}
			fallthrough
		case "放送开始", "放送開始", "首播", "首播日期", "上映日期", "上映时间", "上映時間", "公开日期", "公開日期", "开播时间", "開播時間":
			if date, q := premiereDate(value); q != "" && (info.Quarter == "" || key == "放送开始" || key == "放送開始") {
				info.Premiere, info.Quarter = date, q
			}
		case "总集数", "總集數":
			if total, e := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(value, "集"))); e == nil && total > 0 && total <= 999 {
				info.Total = total
			}
		}
		if m := bgmID.FindStringSubmatch(el.Find("a").AttrOr("href", "")); m != nil {
			info.Bangumi = m[1]
		}
	})
	return info
}
func loadCatalog(c *http.Client, page string) (Catalog, error) {
	res, err := c.Get(page)
	if err != nil {
		return Catalog{}, errors.New("暂时无法访问蜜柑")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Catalog{}, errors.New("番剧页暂不可用")
	}
	info, src, e := parseCatalog(res.Body)
	if e != nil {
		return Catalog{}, e
	}
	base := res.Request.URL
	img, e := base.Parse(src)
	if e != nil || src == "" || img.Scheme != "https" || img.Host != base.Host || !strings.HasPrefix(img.Path, "/images/") {
		return info, nil
	}
	buf, e := fetch(c, img.String())
	if e == nil && len(buf) <= 2<<20 {
		switch typ := http.DetectContentType(buf); typ {
		case "image/jpeg", "image/png", "image/webp":
			info.Cover = "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(buf)
		}
	}
	return info, nil
}
func (a *App) catalog(i Input) (Catalog, error) {
	a.mu.Lock()
	var source string
	if i.Preview != "" {
		if p, ok := a.previews[i.Preview]; ok && time.Since(p.At) < 10*time.Minute {
			source = p.Rule.Source
		}
	} else if s, e := a.get(i.ID); e == nil {
		source = s.Source
	}
	a.mu.Unlock()
	key := catalogKey(source)
	if key == "" {
		return Catalog{}, errors.New("无可用的蜜柑单番资料")
	}
	var cached Catalog
	var raw []byte
	if a.db.QueryRow("SELECT body FROM catalog WHERE id=?", key).Scan(&raw) == nil && unpack(raw, &cached) == nil {
		ttl := 7 * 24 * time.Hour
		if cached.Cover == "" {
			ttl = 10 * time.Minute
		}
		if time.Since(time.Unix(cached.Fetched, 0)) < ttl {
			return cached, nil
		}
	}
	info, e := loadCatalog(a.remote, catalogPage(source))
	if e != nil {
		if cached.Fetched != 0 {
			return cached, nil
		}
		return Catalog{}, e
	}
	if info.Cover == "" {
		info.Cover = cached.Cover
	}
	info.Fetched = time.Now().Unix()
	if raw, e = pack(info); e == nil {
		_, _ = a.db.Exec("INSERT OR REPLACE INTO catalog VALUES(?,?)", key, raw)
	}
	return info, nil
}
