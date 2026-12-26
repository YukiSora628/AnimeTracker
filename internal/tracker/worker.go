package tracker

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (s *Show) discover(items []Item, confirmed bool) int {
	s.Items = items
	s.Error = ""
	s.Failures = 0
	s.Success = time.Now().Unix()
	if mixed(items) {
		s.Error = "检测到多个番名或字幕组，已停止自动提交，请改用单番单字幕组 RSS"
		return 0
	}
	candidates := []Item{}
	for _, it := range items {
		if !it.candidate() {
			continue
		}
		if it.Num > s.Highest {
			s.Highest = it.Num
		}
		if it.Reason == "" && it.Num >= s.Start && s.Episodes[it.Num] == nil {
			candidates = append(candidates, it)
		}
	}
	if !confirmed && len(candidates) > 5 {
		s.Error = "本次新增超过 5 集，已暂停批量提交，请在详情选集或编辑起点"
		return 0
	}
	for _, v := range candidates {
		s.queue(v)
	}
	return len(candidates)
}
func (s *Show) queue(v Item) {
	s.Episodes[v.Num] = &Episode{Title: v.Title, Link: v.Link, Num: v.Num, Status: "queued"}
}
func (a *App) refresh(id string) {
	a.mu.Lock()
	s, e := a.get(id)
	if e != nil || s.State != "active" || s.Next > time.Now().Unix() {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	b, err := fetch(a.remote, s.Source)
	var items []Item
	if err == nil {
		items, err = parseFeed(b, s.Rule)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, e := a.get(id)
	if e != nil || cur.Revision != s.Revision || cur.State != "active" {
		return
	}
	now := time.Now().Unix()
	cur.Checked = now
	cur.Next = now + int64(a.cfg.Interval)*60
	if err != nil {
		cur.Failures++
		cur.Error = err.Error()
		cur.Next = now + int64([]int{300, 900, 1800, 3600}[min(cur.Failures-1, 3)])
		a.log(cur.Name, cur.Error)
	} else {
		n := cur.discover(items, false)
		cur.finish()
		a.log(cur.Name, fmt.Sprintf("检查 %d 条，新增 %d 集  %s", len(items), n, cur.Error))
	}
	if e = a.put(cur); e != nil {
		a.problem = "写入检查结果失败"
	}
}
func (a *App) offline(c *Client, e error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == c {
		a.problem = e.Error()
		a.blocked = errors.Is(e, errKey)
		a.client = nil
		a.version = ""
	}
}
func (a *App) transfer(c *Client, id string, n int) {
	a.mu.Lock()
	s, e := a.get(id)
	if e != nil || a.client != c {
		a.mu.Unlock()
		return
	}
	ep := s.Episodes[n]
	if ep == nil || ep.finished() || ep.Status == "review" || s.State != "active" && ep.Status == "queued" {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	h := ep.Hash
	var data []byte
	if h == "" {
		if strings.HasPrefix(ep.Link, "magnet:") {
			h = magnetID(ep.Link)
		} else {
			data, e = fetch(a.remote, ep.Link)
			if e == nil {
				h = torrentID(data)
			}
		}
	}
	var task *Torrent
	if h != "" {
		task, e = c.lookup(h)
		if e != nil {
			a.offline(c, e)
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, err := a.get(id)
	if err != nil || a.client != c || cur.Revision != s.Revision {
		return
	}
	v := cur.Episodes[n]
	if v == nil || v.Status != ep.Status || v.Link != ep.Link {
		return
	}
	if v.Status == "queued" && h != "" {
		others, loadErr := a.all()
		if loadErr != nil {
			a.problem = "无法核对历史任务"
			return
		}
		for _, other := range others {
			for num, record := range other.Episodes {
				if (other.ID != id || num != n) && record.Hash == h {
					v.Status = "review"
					v.Note = fmt.Sprintf("资源已关联到 %s 第 %d 集，请核对", other.Name, num)
					if a.put(cur) != nil {
						a.problem = "保存核对结果失败"
					}
					return
				}
			}
		}
	}
	before := v.Status
	switch {
	case e != nil:
		v.Note = e.Error()
		v.Attempts++
		if v.Attempts >= 3 {
			v.Status = "review"
		}
	case h == "":
		v.Status = "review"
		v.Note = "无法读取 v1 资源哈希，请核对来源"
	case task != nil:
		v.Hash = h
		v.Progress = task.Progress
		v.Actual = task.Path
		v.Content = task.Content
		v.Note = ""
		switch {
		case task.State == "error" || task.State == "missingFiles":
			v.Status = "review"
			v.Note = "请在 qB 检查文件和任务状态"
		case task.Progress >= 1 && !strings.HasPrefix(task.State, "checking"):
			v.Status = "done"
		default:
			v.Status = "downloading"
			if task.State == "pausedDL" || task.State == "stoppedDL" {
				v.Note = "qB 中已暂停"
			}
		}
	case v.Status == "queued" && cur.State == "active":
		if a.server != nil && !a.server.spaceOK() {
			v.Note = "服务器空间不足，暂缓提交"
			break
		}
		if err := checkRoot(cur.Folder); err != nil {
			v.Status = "review"
			v.Note = err.Error()
			break
		}
		v.Hash = h
		v.Status = "verifying"
		// Existing tasks found by hash are never adopted for automatic deletion.
		v.Managed = a.server != nil
		v.Attempts = 0
		v.Note = "正在核对 qB 任务"
		if a.put(cur) != nil {
			a.problem = "无法保存任务，未提交"
			return
		}
		// No writes may race the durable handoff. Always verify even if qB replies 200.
		a.mu.Unlock()
		addErr := c.add(h, cur.Folder, data)
		a.mu.Lock()
		if addErr != nil {
			a.log(cur.Name, fmt.Sprintf("第 %d 集提交结果未知，将先核对 qB", n))
		}
		a.signal()
		return
	case v.Status == "verifying":
		v.Attempts++
		if v.Attempts >= 4 {
			v.Status = "review"
			v.Note = "未查到任务，请先在 qB 确认，再手动重试"
		}
	case v.Status == "downloading":
		v.Status = "review"
		v.Note = "qB 中未找到原任务，已停止自动提交"
	default:
		return
	}
	cur.finish()
	if a.put(cur) != nil {
		a.problem = "写入下载状态失败"
		return
	}
	if before != v.Status {
		if v.Status == "done" {
			a.wakeUploader()
		}
		label := map[string]string{"downloading": "已关联 qB 任务", "done": "下载完成", "review": v.Note}[v.Status]
		a.log(cur.Name, fmt.Sprintf("第 %d 集 · %s", n, label))
	}
}
func (a *App) cycle() {
	a.mu.Lock()
	list, err := a.all()
	if err != nil {
		a.problem = "读取数据失败"
		a.mu.Unlock()
		return
	}
	a.busy = true
	cfg := a.cfg
	for i := range list {
		s := &list[i]
		n := len(s.Quarters)
		s.roll(season(time.Now()))
		if n != len(s.Quarters) {
			a.put(s)
		}
	}
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.busy = false; a.mu.Unlock() }()
	for _, s := range list {
		select {
		case <-a.quit:
			return
		default:
		}
		if s.State == "active" {
			a.refresh(s.ID)
		}
	}
	a.mu.Lock()
	c := a.client
	blocked := a.blocked
	a.mu.Unlock()
	if c == nil && cfg.configured() && !blocked {
		client, ver, err := login(cfg)
		a.mu.Lock()
		if cfg == a.cfg {
			if err != nil {
				a.problem = err.Error()
				a.blocked = errors.Is(err, errAuth)
			} else {
				a.client = &client
				a.version = ver
				a.problem = ""
				c = &client
				a.wakeUploader()
			}
		}
		a.mu.Unlock()
	}
	if c == nil {
		return
	}
	a.mu.Lock()
	list, err = a.all()
	a.mu.Unlock()
	if err != nil {
		return
	}
	// On the small server, do not queue a whole season in qB before the
	// first completed episode has been processed and space rechecked.
	occupied := false
	if a.server != nil {
		for _, s := range list {
			if s.State == "removed" {
				continue
			}
			for _, ep := range s.Episodes {
				if ep.Status == "verifying" || ep.Status == "downloading" || ep.Status == "done" && (ep.Cloud == "" || ep.Cloud == "preparing" || ep.Cloud == "uploading" || ep.Cleanup == "pending" && ep.CleanupRetry == 0) {
					occupied = true
				}
			}
		}
	}
	for _, s := range list {
		nums := []int{}
		for n, ep := range s.Episodes {
			if !ep.finished() && ep.Status != "review" {
				nums = append(nums, n)
			}
		}
		sort.Ints(nums)
		for _, n := range nums {
			select {
			case <-a.quit:
				return
			default:
			}
			if a.server != nil && s.Episodes[n].Status == "queued" {
				if occupied || s.State != "active" {
					continue
				}
				occupied = true
			}
			a.transfer(c, s.ID, n)
		}
	}
}
func (a *App) worker() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		a.cycle()
		select {
		case <-a.quit:
			return
		case <-ticker.C:
		case <-a.wake:
		}
	}
}
