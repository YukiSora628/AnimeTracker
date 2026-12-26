package tracker

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"animetracker/internal/cloud"
	"animetracker/internal/platform"
)

func uid() string { var b [20]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func season(t time.Time) string {
	return fmt.Sprintf("%04d-%02d", t.Year(), 1+((int(t.Month())-1)/3)*3)
}

var quarterPattern = regexp.MustCompile(`^[1-9]\d{3}-(01|04|07|10)$`)

type Episode struct {
	Managed                                 bool           `json:",omitempty"`
	Receipt                                 *cloud.Receipt `json:",omitempty"`
	Cleanup                                 string         `json:",omitempty"`
	CleanupError                            string         `json:",omitempty"`
	CleanupRetry                            int64          `json:",omitempty"`
	Cloud                                   string         `json:",omitempty"`
	CloudError                              string         `json:",omitempty"`
	CloudRetry                              int64          `json:",omitempty"`
	Watched                                 bool
	Content                                 string `json:",omitempty"`
	Num                                     int
	Title, Link, Status, Hash, Note, Actual string
	Progress                                float64
	Attempts                                int
}
type Show struct {
	Rule
	LastPlayed                  int
	CatalogKey                  string `json:",omitempty"`
	ID, State, Error            string
	Revision, Highest, Failures int
	Checked, Success, Next      int64
	Quarters                    []string
	Items                       []Item
	Episodes                    map[int]*Episode
}

func (s *Show) public() Show {
	copy := *s
	// Older clients filter on Quarters. Do not expose the background
	// tracking history as additional library categories.
	copy.Quarters = []string{s.Quarter}
	copy.CatalogKey = catalogKey(s.Source)
	copy.Source = ""
	copy.Items = hide(s.Items)
	copy.Episodes = map[int]*Episode{}
	for k, v := range s.Episodes {
		ep := *v
		ep.Link = ""
		ep.Content = ""
		ep.Receipt = nil
		copy.Episodes[k] = &ep
	}
	return copy
}

// Backdating a new subscription or resuming a paused one doesn't mean we
// tracked it through all intervening seasons. Keep only actual memberships.
func (s *Show) joinCurrent(q string) {
	if s.State != "active" || q <= s.Quarter || s.effectiveKind() == kindMovie {
		return
	}
	if len(s.Quarters) == 0 || s.Quarters[len(s.Quarters)-1] < q {
		s.Quarters = append(s.Quarters, q)
	}
}

func (s *Show) roll(q string) {
	if s.State != "active" || q < s.Quarter || s.effectiveKind() == kindMovie {
		return
	}
	for _, v := range s.Quarters {
		if v == q {
			return
		}
	}
	start := s.Quarter
	if n := len(s.Quarters); n > 0 {
		start = s.Quarters[n-1]
	}
	t, err := time.Parse("2006-01", start)
	end, endErr := time.Parse("2006-01", q)
	if err != nil || endErr != nil {
		return
	}
	for t = t.AddDate(0, 3, 0); !t.After(end); t = t.AddDate(0, 3, 0) {
		s.Quarters = append(s.Quarters, t.Format("2006-01"))
	}
}
func (s *Show) finish() {
	if s.State != "active" || s.Total == 0 || s.Start > s.Total {
		return
	}
	for n := s.Start; n <= s.Total; n++ {
		ep := s.Episodes[n]
		if ep == nil || !ep.finished() {
			return
		}
	}
	for _, ep := range s.Episodes {
		if !ep.finished() {
			return
		}
	}
	s.State = "done"
}
func (e *Episode) finished() bool { return e.Status == "done" || e.Status == "skipped" }

type Preview struct {
	Rule     Rule
	Items    []Item
	At       time.Time
	ID       string
	Revision int
}
type Log struct {
	At            int64
	Name, Message string
}
type App struct {
	server                        *serverMode
	openLocal                     func(string) error
	mu                            sync.Mutex
	pickerMu                      sync.Mutex
	pickFolder                    func(string) (string, error)
	db                            *sql.DB
	cfg                           Settings
	previews                      map[string]Preview
	remote                        *http.Client
	token, host, version, problem string
	client                        *Client
	wake                          chan bool
	quit                          chan struct{}
	busy, blocked                 bool
}

func openApp(dir string) (*App, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "tracker.db"))
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS shows(id TEXT PRIMARY KEY, body BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS catalog(id TEXT PRIMARY KEY,body BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY,body BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS runs(at INTEGER, name TEXT, message TEXT);
 PRAGMA user_version=1;`)
	if e != nil {
		return nil, e
	}
	home, _ := os.UserHomeDir()
	a := &App{db: db, cfg: Settings{Address: "http://127.0.0.1:8080", User: "admin", Interval: 20, Root: filepath.Join(home, "Downloads", "Anime")}, remote: externalClient(), previews: map[string]Preview{}, wake: make(chan bool, 1), quit: make(chan struct{})}
	a.pickFolder = platform.ChooseDownloadFolder
	a.openLocal = platform.ShellOpen
	var raw []byte
	e = db.QueryRow("SELECT body FROM settings WHERE id=1").Scan(&raw)
	if e == nil {
		e = unpack(raw, &a.cfg)
	}
	if e != nil && e != sql.ErrNoRows {
		return nil, e
	}
	if a.cfg.Auth == "" {
		a.cfg.Auth = "password"
	}
	if !a.cfg.configured() && a.cfg.Address == "http://127.0.0.1:8080" {
		if addr, err := detectQB(); err == nil {
			a.cfg.Address = addr
		}
	}
	return a, nil
}
func pack(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return platform.Protect(b, true)
}
func unpack(b []byte, v any) error {
	b, e := platform.Protect(b, false)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func (a *App) put(s *Show) error {
	b, e := pack(s)
	if e != nil {
		return e
	}
	_, e = a.db.Exec("INSERT OR REPLACE INTO shows VALUES(?,?)", s.ID, b)
	return e
}
func (a *App) get(id string) (*Show, error) {
	var b []byte
	var s Show
	if e := a.db.QueryRow("SELECT body FROM shows WHERE id=?", id).Scan(&b); e != nil {
		return nil, errors.New("未找到追番记录")
	}
	if e := unpack(b, &s); e != nil {
		return nil, e
	}
	return &s, nil
}
func (a *App) all() ([]Show, error) {
	rows, e := a.db.Query("SELECT body FROM shows")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Show{}
	for rows.Next() {
		var b []byte
		var s Show
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = unpack(b, &s); e != nil {
			return nil, e
		}
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, rows.Err()
}
func (a *App) log(name, msg string) {
	now := time.Now().Unix()
	a.db.Exec("INSERT INTO runs VALUES(?,?,?)", now, name, msg)
	a.db.Exec("DELETE FROM runs WHERE at<?", now-30*86400)
}
func (a *App) logs() []Log {
	rows, e := a.db.Query("SELECT at,name,message FROM runs ORDER BY rowid DESC LIMIT 100")
	logs := []Log{}
	if e != nil {
		return logs
	}
	defer rows.Close()
	for rows.Next() {
		var l Log
		if rows.Scan(&l.At, &l.Name, &l.Message) == nil {
			logs = append(logs, l)
		}
	}
	return logs
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

func validFolder(s string) bool {
	return s != "" && len([]rune(s)) <= 90 && !strings.ContainsAny(s, "<>:\"/\\|?*\r\n\t\x00") && s == strings.Trim(s, " .") && !reserved.MatchString(s)
}
func folder(root string, r Rule) string {
	return filepath.Join(root, r.Quarter[:4]+"年"+r.Quarter[5:]+"月", r.Folder)
}
func checkRoot(root string) error {
	if !platform.LocalRoot(root) {
		return errors.New("请选择有效的本机绝对路径")
	}
	// The server and qB share the setgid download directory.
	if e := os.MkdirAll(root, 0770); e != nil {
		return errors.New("无法创建下载目录")
	}
	f, e := os.CreateTemp(root, ".writable-")
	if e != nil {
		return errors.New("目录不可写")
	}
	f.Close()
	return os.Remove(f.Name())
}
func (a *App) signal() {
	select {
	case a.wake <- true:
	default:
	}
}
