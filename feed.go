package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

type Rule struct {
	TaggedOnly                                                         bool
	Kind, ResolvedKind                                                 string
	Name, Quarter, Source, Folder, Quality, Language, Include, Exclude string
	Start, Total, Offset                                               int
}
type Item struct {
	Title, Link, Reason string
	Num                 int
	// Revalidated for every fetched feed. Not persisted or sent to the UI.
	scope *mikanScope
}

const versionConflict = "同集多个版本，请选定"

func (it Item) candidate() bool {
	return it.Num > 0 && (it.Reason == "" || it.Reason == versionConflict)
}

func mixed(items []Item) bool {
	first := ""
	var scope *mikanScope
	for _, it := range items {
		if !it.candidate() {
			continue
		}
		if it.scope != nil {
			if first != "" || (scope != nil && *scope != *it.scope) {
				return true
			}
			scope = it.scope
			continue
		}
		if scope != nil {
			return true
		}
		key := seriesKey(it.Title)
		if key == "" {
			continue
		}
		if first != "" && key != first {
			return true
		}
		first = key
	}
	return false
}
func hide(items []Item) []Item {
	out := append([]Item{}, items...)
	for i := range out {
		out[i].Link = ""
	}
	return out
}

var (
	markers = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s\d{1,2}e(\d{1,3})(?:v\d+)?(?:[^a-z0-9]|$)`),
		regexp.MustCompile(`(?i)第\s*(\d{1,3})\s*[话話集回]`),
		regexp.MustCompile(`(?i)[\[【(（]\s*(\d{1,3})(?:v\d+)?(?:\s*end)?\s*[\]】)）]`),
		regexp.MustCompile(`(?i)\s[-–—]\s*(\d{1,3})(?:v\d+)?(?:$|[\s\[【(])`),
	}
	// A bilingual release may be traditional Chinese + Japanese. Require
	// an explicit script marker rather than inferring a script from 双语.
	simplified  = regexp.MustCompile(`(?i)[简簡](?:体|體|中|日|英|繁|双|雙|内|內|字|译|譯|版|熟|$|[^\p{Han}])|[繁日][简簡]|(?:^|[^a-z0-9])(?:chs(?:cht)?|chtchs|zh[-_ ]?(?:hans|cn|chs)|sc|gb(?:2312|k)?)(?:[^a-z0-9]|$)`)
	traditional = regexp.MustCompile(`(?i)繁(?:体|體|中|日|英|简|簡|双|雙|内|內|字|译|譯|版|熟|$|[^\p{Han}])|[简簡日]繁|(?:^|[^a-z0-9])(?:cht(?:chs)?|chscht|zh[-_ ]?(?:hant|tw|hk|cht)|tc|big5)(?:[^a-z0-9]|$)`)
	fileSize    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])\d+(?:\.\d+)?\s*[mgt]i?b\b`)
	versionTag  = regexp.MustCompile(`(?i)[\[【(（]\s*(?:(?:2160|1080|720|480)p|4k|x26[45]|h\.?26[45]|hevc|avc|mp4|mkv|chs|cht|gb|big5|[简簡繁][简簡繁中日体體双雙语語内內嵌封字幕]*)\s*[\]】)）]`)
)

func subtitleLabel(t string) string {
	t = fileSize.ReplaceAllString(t, " ")
	sc, tc := simplified.MatchString(t), traditional.MatchString(t)
	switch {
	case sc && tc:
		return "简繁"
	case sc:
		return "简中"
	case tc:
		return "繁中"
	default:
		return ""
	}
}

func parseTitle(t string, r Rule) (int, string) {
	num, reason := episodeNumber(t, r)
	if reason != "" {
		return 0, reason
	}
	s := strings.ToLower(t)
	if r.Quality != "" && !strings.Contains(s, strings.ToLower(r.Quality)) {
		return num, "分辨率不符"
	}
	if r.Language != "" {
		tag := subtitleLabel(t)
		if tag == "" {
			return num, "未标明简繁"
		}
		if tag != r.Language && tag != "简繁" {
			return num, "字幕不符 · " + tag
		}
	}
	for _, w := range strings.Fields(strings.ToLower(r.Exclude)) {
		if strings.Contains(s, w) {
			return num, "命中排除词"
		}
	}
	for _, w := range strings.Fields(strings.ToLower(r.Include)) {
		if !strings.Contains(s, w) {
			return num, "缺少包含词"
		}
	}
	return num, ""
}
func validURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http") && (u.Port() == "" || u.Port() == "80" || u.Port() == "443")
}
func externalClient() *http.Client {
	d := net.Dialer{Timeout: 8 * time.Second}
	tr := &http.Transport{IdleConnTimeout: 30 * time.Second, MaxIdleConnsPerHost: 2, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			ip = ip.Unmap()
			if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || netip.MustParsePrefix("0.0.0.0/8").Contains(ip) || netip.MustParsePrefix("64:ff9b::/96").Contains(ip) {
				continue
			}
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, errors.New("地址不可用")
	}}
	return &http.Client{Timeout: 18 * time.Second, Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || !validURL(req.URL.String()) {
			return errors.New("跳转不可用")
		}
		return nil
	}}
}
func fetch(client *http.Client, s string) ([]byte, error) {
	if !validURL(s) {
		return nil, errors.New("仅支持公开的 HTTP(S) 订阅或种子地址")
	}
	resp, e := client.Get(s)
	if e != nil {
		return nil, errors.New("无法连接来源，请检查网址和网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("来源返回 HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if e != nil || len(b) > 4<<20 {
		return nil, errors.New("读取失败或内容超过 4 MB")
	}
	return b, nil
}
func parseFeed(data []byte, r Rule) ([]Item, error) {
	return readFeed(data, &r)
}
func readFeed(data []byte, r *Rule) ([]Item, error) {
	f, e := gofeed.NewParser().Parse(bytes.NewReader(data))
	if e != nil || len(f.Items) == 0 {
		return nil, errors.New("没有找到 RSS 条目，请使用单番单字幕组的订阅链接")
	}
	if len(f.Items) > 500 {
		return nil, errors.New("条目过多，请使用单番源")
	}
	var scope *mikanScope
	if requested, ok := singleGroupScope(r.Source); ok {
		if declared, single := singleGroupScope(f.Link); single {
			if requested != declared {
				return nil, errors.New("蜜柑返回的番剧或字幕组编号与订阅不符，已停止自动提交")
			}
			scope = &requested
		}
	}
	if err := r.resolveKind(f.Items); err != nil {
		return nil, err
	}
	out := []Item{}
	counts := map[int]int{}
	seen := map[string]bool{}
	for _, v := range f.Items {
		t := strings.TrimSpace(v.Title)
		num, reason := parseTitle(t, *r)
		link := ""
		for _, enc := range v.Enclosures {
			if enc.Type == "application/x-bittorrent" || strings.HasPrefix(enc.URL, "magnet:") || strings.Contains(enc.URL, ".torrent") {
				link = enc.URL
				break
			}
		}
		if link == "" && (strings.HasPrefix(v.Link, "magnet:") || strings.Contains(v.Link, ".torrent")) {
			link = v.Link
		}
		if !strings.HasPrefix(link, "magnet:") && !validURL(link) {
			reason = "无可用资源链接"
		}
		if reason == "" {
			key := fmt.Sprint(num, "/", link)
			if seen[key] {
				continue
			}
			seen[key] = true
			counts[num]++
		}
		out = append(out, Item{Title: t, Link: link, Reason: reason, Num: num, scope: scope})
	}
	for i, it := range out {
		if it.Reason == "" && counts[it.Num] > 1 {
			out[i].Reason = versionConflict
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Num > out[j].Num })
	return out, nil
}
func magnetID(s string) string {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "magnet" {
		return ""
	}
	for _, v := range u.Query()["xt"] {
		v = strings.ToLower(v)
		if !strings.HasPrefix(v, "urn:btih:") {
			continue
		}
		h := v[9:]
		if len(h) == 32 {
			b, e := base32.StdEncoding.DecodeString(strings.ToUpper(h))
			if e == nil {
				return hex.EncodeToString(b)
			}
		}
		if len(h) == 40 {
			if _, e := hex.DecodeString(h); e == nil {
				return h
			}
		}
	}
	return ""
}

// Walk the encoded bytes without reserializing the info dictionary.
func torrentID(b []byte) string {
	pos := 0
	start, end := -1, -1
	v1 := false
	var read func(int, bool) bool
	read = func(depth int, inInfo bool) bool {
		if depth > 48 || pos >= len(b) {
			return false
		}
		ch := b[pos]
		pos++
		switch ch {
		case 'd', 'l':
			for pos < len(b) && b[pos] != 'e' {
				key := ""
				if ch == 'd' {
					k := pos
					if b[k] < '0' || b[k] > '9' || !read(depth+1, false) {
						return false
					}
					key = string(b[k:pos])
				}
				x := pos
				info := depth == 0 && key == "4:info"
				if !read(depth+1, info) {
					return false
				}
				if info {
					if start >= 0 || b[x] != 'd' {
						return false
					}
					start, end = x, pos
				}
				if inInfo && key == "6:pieces" {
					v1 = true
				}
			}
			if pos >= len(b) {
				return false
			}
			pos++
			return true
		case 'i':
			j := bytes.IndexByte(b[pos:], 'e')
			if j < 1 || j > 20 {
				return false
			}
			if _, e := strconv.ParseInt(string(b[pos:pos+j]), 10, 64); e != nil {
				return false
			}
			pos += j + 1
			return true
		default:
			if ch < '0' || ch > '9' {
				return false
			}
			k := pos - 1
			for pos < len(b) && b[pos] >= '0' && b[pos] <= '9' {
				pos++
			}
			if pos >= len(b) || b[pos] != ':' || pos-k > 8 {
				return false
			}
			n, _ := strconv.Atoi(string(b[k:pos]))
			pos += n + 1
			return pos <= len(b)
		}
	}
	if !read(0, false) || pos != len(b) || start < 0 || !v1 {
		return ""
	}
	sum := sha1.Sum(b[start:end])
	return hex.EncodeToString(sum[:])
}
