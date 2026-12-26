package tracker

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"animetracker/internal/platform"
)

type Input struct {
	Rule
	BangumiID            uint32
	Config               Settings
	ID, Preview, Action  string
	Revision, Num, Index int
	Pause, Confirm       bool
	Watched              bool
	Backfill             []int
	Choices              map[int]int
}

func respond(w http.ResponseWriter, result any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		w.WriteHeader(422)
		result = map[string]string{"error": err.Error()}
	}
	json.NewEncoder(w).Encode(result)
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	if r.Host != a.host || r.Method != "POST" || r.Header.Get("Origin") != "http://"+a.host || a.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Tracker")), []byte(a.token)) != 1 {
		http.Error(w, "请重新双击打开管理页", 403)
		return
	}
	var in Input
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil {
		respond(w, nil, errors.New("参数错误"))
		return
	}
	result, e := a.handle(strings.TrimPrefix(r.URL.Path, "/api/v1/"), in)
	respond(w, result, e)
}
func (a *App) handle(op string, i Input) (any, error) {
	if a.server != nil {
		switch op {
		case "quit", "open-folder", "pick-folder", "detect":
			return nil, errors.New("服务器模式不支持此操作")
		case "settings", "test":
			interval := i.Config.Interval
			i.Config = a.server.qb
			i.Config.Interval = interval
		case "play", "played", "retry-upload":
			return a.cloudAction(op, i)
		}
	}
	switch op {
	case "mikan-search":
		return searchMikan(a.remote, i.Name)
	case "mikan-groups":
		if i.Source != "" {
			_, id := catalogTarget(i.Source)
			client := *a.remote
			client.Timeout = 4 * time.Second
			return mikanGroups(&client, id)
		}
		return mikanGroups(a.remote, i.BangumiID)
	case "catalog":
		return a.catalog(i)
	case "play", "open-folder", "watched":
		return a.media(op, i)
	}
	// The native dialog may stay open indefinitely. Keep the scheduler and
	// other requests running, but never stack dialogs from different tabs.
	if op == "pick-folder" {
		if !a.pickerMu.TryLock() {
			return nil, errors.New("已有文件夹选择窗口，请先完成选择或取消")
		}
		defer a.pickerMu.Unlock()
		return a.pickFolder(i.Folder)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch op {
	case "state":
		list, e := a.all()
		if e != nil {
			return nil, e
		}
		for j := range list {
			list[j] = list[j].public()
			if a.server != nil {
				for _, ep := range list[j].Episodes {
					if ep.Status == "done" && ep.Cloud == "" {
						ep.Cloud = "pending"
					}
				}
			}
		}
		cfg := a.cfg
		cfg.Password = ""
		cfg.APIKey = ""
		return map[string]any{"server": a.server != nil, "shows": list, "settings": cfg, "configured": a.cfg.configured(), "version": a.version, "problem": a.problem, "quarter": season(time.Now()), "logs": a.logs(), "busy": a.busy}, nil
	case "detect":
		return detectQB()
	case "settings", "test":
		cfg := i.Config
		if e := cfg.prepare(a.cfg, op == "test"); e != nil {
			return nil, e
		}
		if op == "test" {
			a.mu.Unlock()
			_, v, e := login(cfg)
			a.mu.Lock()
			return v, e
		}
		if cfg.Interval < 10 || cfg.Interval > 120 {
			return nil, errors.New("检查间隔应为 10–120 分钟")
		}
		if e := checkRoot(cfg.Root); e != nil {
			return nil, e
		}
		if cfg.Auto != a.cfg.Auto {
			if e := platform.Autostart(cfg.Auto); e != nil {
				return nil, e
			}
		}
		saved := cfg
		if a.server != nil {
			saved.Password = ""
			saved.APIKey = ""
		}
		b, e := pack(saved)
		if e != nil {
			return nil, e
		}
		if _, e = a.db.Exec("INSERT OR REPLACE INTO settings VALUES(1,?)", b); e != nil {
			return nil, e
		}
		a.cfg = cfg
		a.client = nil
		a.blocked = false
		a.problem = ""
		a.version = ""
		a.signal()
		return true, nil
	case "preview":
		r := i.Rule
		r.ResolvedKind = ""
		r.TaggedOnly = false
		if r.Kind == "" {
			r.Kind = kindAuto
		}
		var existing map[int]*Episode
		if !validFolder(r.Folder) || strings.TrimSpace(r.Name) == "" || !quarterPattern.MatchString(r.Quarter) || r.Total < 0 || r.Total > 999 || r.Offset < -999 || r.Offset > 999 {
			return nil, errors.New("请检查番名、季度、总集数和文件夹名（不能含路径分隔符）")
		}
		if i.ID != "" {
			s, e := a.get(i.ID)
			if e != nil {
				return nil, e
			}
			if i.Revision != s.Revision {
				return nil, errors.New("记录已变更，请重新打开")
			}
			if r.Source == "" {
				r.Source = s.Source
			}
			existing = s.Episodes
			if r.Start == 0 {
				r.Start = s.Start
			}
		}
		a.mu.Unlock()
		data, e := fetch(a.remote, r.Source)
		var items []Item
		if e == nil {
			items, e = readFeed(data, &r)
		}
		a.mu.Lock()
		if e != nil {
			return nil, e
		}
		if r.Start < 1 {
			r.Start = 1
		}
		k := uid()
		for key, p := range a.previews {
			if time.Since(p.At) > 10*time.Minute {
				delete(a.previews, key)
			}
		}
		if len(a.previews) > 40 {
			return nil, errors.New("预览次数过多，请稍后再试")
		}
		p := Preview{r, items, time.Now(), i.ID, i.Revision}
		a.previews[k] = p
		result := p.response(k, folder(a.cfg.Root, r), existing)
		result["catalogKey"] = catalogKey(r.Source)
		return result, nil
	case "save":
		p, ok := a.previews[i.Preview]
		if !ok || time.Since(p.At) > 10*time.Minute {
			return nil, errors.New("预览已过期，请刷新")
		}
		r := p.Rule
		if i.Start != 0 && r.effectiveKind() != kindMovie {
			r.Start = i.Start
		}
		if r.Start < 1 || r.Start > 1000 {
			return nil, errors.New("起始集数无效")
		}
		list, e := a.all()
		if e != nil {
			return nil, e
		}
		path := folder(a.cfg.Root, r)
		s := &Show{ID: uid(), State: "active", Episodes: map[int]*Episode{}, Quarters: []string{r.Quarter}}
		if p.ID != "" {
			s, e = a.get(p.ID)
			if e != nil {
				return nil, e
			}
			if s.Revision != p.Revision {
				return nil, errors.New("已被修改，请重新预览")
			}
			path = s.Folder
			r.Quarter = s.Quarter
			if len(s.Episodes) > 0 && r.Offset != s.Offset {
				return nil, errors.New("已有分集记录，不能再改变编号偏移")
			}
			changedKind := r.effectiveKind() != s.effectiveKind()
			if changedKind {
				s.Highest = 0
			}
			for n, v := range s.Episodes {
				if changedKind && v.Status != "queued" {
					return nil, errors.New("已有下载或观看记录，不能更换番剧类型，请使用独立订阅")
				}
				if v.Status == "queued" && (changedKind || r.Total != s.Total || r.Source != s.Source || r.Start != s.Start || r.Include != s.Include || r.Exclude != s.Exclude || r.Quality != s.Quality || r.Language != s.Language) {
					delete(s.Episodes, n)
				}
			}
		}
		for _, v := range list {
			if v.ID != s.ID && (v.Source == r.Source || strings.EqualFold(path, v.Folder)) {
				return nil, fmt.Errorf("订阅或目录已存在，请检查「%s」及归档列表", v.Name)
			}
		}
		s.Rule = r
		s.Folder = path
		s.Revision++
		s.State = "active"
		s.Checked = time.Now().Unix()
		s.Next = 0
		if i.Pause {
			s.State = "paused"
		}
		if err := p.apply(s, i); err != nil {
			return nil, err
		}
		n := 0
		for _, ep := range s.Episodes {
			if ep.Status == "queued" {
				n++
			}
		}
		if !i.Pause && n > 5 && !i.Confirm {
			return nil, errors.New("本次超过 5 集，请确认批量提交")
		}
		s.joinCurrent(season(time.Now()))
		if e = a.put(s); e != nil {
			return nil, e
		}
		delete(a.previews, i.Preview)
		a.log(s.Name, fmt.Sprintf("订阅已保存，起点为第 %d 集", s.Start))
		a.signal()
		return s.ID, nil
	case "check":
		list, e := a.all()
		if e != nil {
			return nil, e
		}
		for j := range list {
			s := &list[j]
			if s.State == "active" && (i.ID == "" || i.ID == s.ID) {
				s.Next = 0
				if e = a.put(s); e != nil {
					return nil, e
				}
			}
		}
		a.signal()
		return true, nil
	case "action":
		s, e := a.get(i.ID)
		if e != nil {
			return nil, e
		}
		if s.Revision != i.Revision {
			return nil, errors.New("记录已更新，请重试")
		}
		switch i.Action {
		case "paused", "archived", "done", "removed":
			s.State = i.Action
		case "active":
			if s.State == "paused" || s.State == "archived" || s.State == "removed" {
				return nil, errors.New("请先编辑预览后启用")
			}
			s.State = "active"
			s.Next = 0
		case "queue":
			if i.Index < 0 || i.Index >= len(s.Items) || s.State != "active" {
				return nil, errors.New("请先启用订阅")
			}
			it := s.Items[i.Index]
			if it.Title != i.Name || it.Num != i.Num || !it.candidate() || s.Episodes[it.Num] != nil {
				return nil, errors.New("候选已变化或本集已有记录")
			}
			s.queue(it)
		case "retry", "skip":
			ep := s.Episodes[i.Num]
			if i.Num < 1 || i.Num > 999 || ep != nil && ep.Status != "review" && ep.Status != "queued" {
				return nil, errors.New("当前状态不能操作")
			}
			if i.Action == "skip" {
				s.Episodes[i.Num] = &Episode{Num: i.Num, Status: "skipped"}
			} else if ep != nil {
				ep.Status = "queued"
				ep.Hash = ""
				ep.Managed = false
				ep.Attempts = 0
				ep.Note = ""
			}
		default:
			return nil, errors.New("未知操作")
		}
		s.Revision++
		s.finish()
		if e = a.put(s); e != nil {
			return nil, e
		}
		a.log(s.Name, "已更新追番记录")
		a.signal()
		return true, nil
	case "quit":
		select {
		case <-a.quit:
		default:
			close(a.quit)
		}
		return true, nil
	}
	return nil, errors.New("接口不存在")
}
func seriesKey(t string) string {
	t = releaseTag.ReplaceAllString(t, " ")
	t = specialNum.ReplaceAllStringFunc(t, func(match string) string {
		pos := specialNum.FindStringSubmatchIndex(match)
		return match[:pos[2]] + match[pos[4]:]
	})
	key := t
	for _, re := range markers {
		if m := re.FindStringIndex(t); m != nil && m[0] < len(key) {
			key = t[:m[0]]
		}
	}
	return strings.ToLower(strings.Join(strings.Fields(versionTag.ReplaceAllString(key, " ")), " "))
}
