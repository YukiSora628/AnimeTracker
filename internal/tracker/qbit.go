package tracker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Settings struct {
	Address, User, Password, Root string
	Auth, APIKey                  string
	Interval                      int
	Auto                          bool
}

var keyFormat = regexp.MustCompile(`^qbt_[A-Za-z0-9]{28}$`)
var errAuth = errors.New("qB 拒绝认证")
var errKey = fmt.Errorf("%w，请核对 API Key 和 qB 版本（需要 5.2 或更高版本）", errAuth)

func (s Settings) configured() bool {
	if s.Auth == "key" {
		return s.APIKey != ""
	}
	return s.Password != ""
}

// Only reuse a stored credential for the original endpoint and identity.
func (s *Settings) prepare(old Settings, test bool) error {
	s.Address = strings.TrimRight(strings.Replace(strings.TrimSpace(s.Address), "//localhost:", "//127.0.0.1:", 1), "/")
	if !localAddress(s.Address) {
		return errors.New("请使用本机地址 http://127.0.0.1:端口")
	}
	switch s.Auth {
	case "key":
		s.Password = ""
		s.APIKey = strings.TrimSpace(s.APIKey)
		if s.APIKey == "" && old.Auth == "key" && old.Address == s.Address {
			s.APIKey = old.APIKey
		}
		if s.APIKey != "" && !keyFormat.MatchString(s.APIKey) {
			return errors.New("API Key 应为 qbt_ 开头的 32 位密钥")
		}
	case "", "password":
		s.Auth = "password"
		s.APIKey = ""
		if s.Password == "" && old.Auth != "key" && old.Address == s.Address && old.User == s.User {
			s.Password = old.Password
		}
		if s.Password != "" && strings.TrimSpace(s.User) == "" {
			return errors.New("请填写 Web UI 用户名")
		}
	default:
		return errors.New("未知的 qB 认证方式")
	}
	if !s.configured() && (test || old.configured()) {
		if s.Auth == "key" {
			return errors.New("请填写此地址对应的 API Key")
		}
		return errors.New("请填写此地址和账号对应的 Web UI 密码")
	}
	return nil
}

type Torrent struct {
	Tags        string
	Content     string `json:"content_path"`
	Hash, State string
	Progress    float64
	Path        string `json:"save_path"`
}
type Client struct {
	addr string
	key  string
	http *http.Client
}

func (c Client) request(path, ct string, body io.Reader) ([]byte, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequest(method, c.addr+"/api/v2/"+path, body)
	if err != nil {
		return nil, errors.New("下载器地址格式错误")
	}
	req.Header.Set("Origin", c.addr)
	req.Header.Set("Referer", c.addr+"/")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	res, e := c.http.Do(req)
	if e != nil {
		return nil, errors.New("qB 连接失败，请确认 WebUI 已启动")
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if e != nil {
		return nil, errors.New("读取 qB 响应失败")
	}
	if res.StatusCode == 401 || res.StatusCode == 403 || strings.EqualFold(strings.TrimSpace(string(b)), "Fails.") {
		if c.key != "" {
			return nil, errKey
		}
		return nil, fmt.Errorf("%w，请检查用户名、密码和 Web UI 访问限制", errAuth)
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("qB 返回 HTTP %d", res.StatusCode)
	}
	return b, nil
}
func localAddress(addr string) bool {
	u, e := url.Parse(addr)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || addr != "http://"+u.Host {
		return false
	}
	p, err := strconv.Atoi(u.Port())
	return err == nil && p >= 1 && p <= 65535
}
func login(cfg Settings) (Client, string, error) {
	if e := cfg.prepare(Settings{}, true); e != nil {
		return Client{}, "", e
	}
	c := Client{addr: cfg.Address, key: cfg.APIKey, http: &http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if cfg.Auth == "password" {
		c.http.Jar, _ = cookiejar.New(nil)
		form := url.Values{"username": {cfg.User}, "password": {cfg.Password}}
		if _, e := c.request("auth/login", "application/x-www-form-urlencoded", strings.NewReader(form.Encode())); e != nil {
			return c, "", e
		}
	}
	v, e := c.request("app/version", "", nil)
	if e != nil {
		return c, "", e
	}
	if !strings.HasPrefix(string(v), "v4.") && !strings.HasPrefix(string(v), "v5.") {
		return c, "", errors.New("无法识别 qB 版本")
	}
	api, e := c.request("app/webapiVersion", "", nil)
	if e != nil {
		return c, "", e
	}
	return c, fmt.Sprintf("%s · API %s", v, api), nil
}
func (c Client) lookup(hash string) (*Torrent, error) {
	b, e := c.request("torrents/info?hashes="+url.QueryEscape(hash), "", nil)
	if e != nil {
		return nil, e
	}
	var list []Torrent
	if json.Unmarshal(b, &list) != nil {
		return nil, errors.New("qB 任务列表格式异常")
	}
	for _, t := range list {
		if strings.EqualFold(t.Hash, hash) {
			return &t, nil
		}
	}
	return nil, nil
}
func (c Client) add(hash, folder string, data []byte) error {
	buf := new(bytes.Buffer)
	w := multipart.NewWriter(buf)
	if len(data) > 0 {
		part, err := w.CreateFormFile("torrents", hash+".torrent")
		if err != nil {
			return err
		}
		part.Write(data)
	} else {
		w.WriteField("urls", "magnet:?xt=urn:btih:"+hash)
	}
	for k, v := range map[string]string{"savepath": folder, "autoTMM": "false", "paused": "false", "stopped": "false", "tags": "AnimeTracker"} {
		w.WriteField(k, v)
	}
	w.Close()
	_, e := c.request("torrents/add", w.FormDataContentType(), buf)
	return e
}
