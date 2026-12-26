package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"animetracker/internal/cloud"
)

func (a *App) nextCleanup() (*Show, *Episode, *Client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		return nil, nil, nil
	}
	list, err := a.all()
	if err != nil {
		return nil, nil, nil
	}
	for i := range list {
		s := &list[i]
		if s.State == "removed" {
			continue
		}
		for _, ep := range s.Episodes {
			if ep.Status == "done" && ep.Cloud == "ready" && ep.Managed && ep.Receipt != nil && ep.Cleanup == "pending" && ep.CleanupRetry <= time.Now().Unix() {
				return s, ep, a.client
			}
		}
	}
	return nil, nil, nil
}

func (a *App) cleanupNext(ctx context.Context) bool {
	s, ep, c := a.nextCleanup()
	if ep == nil {
		return false
	}
	job, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	state, msg := a.cleanVideo(job, s, ep, c)
	if ctx.Err() != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, err := a.get(s.ID)
	if err != nil {
		return false
	}
	v := cur.Episodes[ep.Num]
	if v == nil || v.Hash != ep.Hash || v.Cleanup != "pending" {
		return false
	}
	v.Cleanup, v.CleanupError, v.CleanupRetry = state, msg, 0
	if state == "pending" {
		v.CleanupRetry = time.Now().Add(5 * time.Minute).Unix()
	}
	if state == "done" {
		v.Actual = ""
		v.Content = ""
		v.Receipt = nil
		msg = "已清理 qB 任务和下载文件"
	}
	if a.put(cur) != nil {
		return false
	}
	if ep.CleanupError != msg {
		a.log(s.Name, fmt.Sprintf("第 %d 集 · %s", ep.Num, msg))
	}
	a.signal()
	return true
}

var singleHash = regexp.MustCompile("^[a-f0-9]{40}$")

func (a *App) cleanVideo(ctx context.Context, s *Show, ep *Episode, c *Client) (string, string) {
	proof := ep.Receipt
	if !singleHash.MatchString(ep.Hash) || !ep.Managed || proof == nil || ep.Cloud != "ready" || ep.Status != "done" {
		return "retained", "无法确认任务归属，已保留源文件"
	}
	// Recheck even after a restart or a previous ambiguous qB response.
	if err := a.server.store.Verify(ctx, objectKey(s, ep), proof); err != nil {
		return "pending", "OSS 复核失败，稍后重试清理"
	}
	b, err := c.request("torrents/info", "", nil)
	var tasks []Torrent
	if err != nil || json.Unmarshal(b, &tasks) != nil || tasks == nil {
		if err != nil {
			a.offline(c, err)
		}
		return "pending", "暂时无法核对 qB 任务"
	}
	var task *Torrent
	for i := range tasks {
		t := &tasks[i]
		if strings.EqualFold(t.Hash, ep.Hash) {
			task = t
			continue
		}
		if t.Content != "" && overlaps(t.Content, ep.Content) {
			return "retained", "其他任务共用下载路径，已保留源文件"
		}
	}
	if task == nil {
		return absentResult(proof.Source)
	}
	root := a.server.qb.Root
	if task.Progress != 1 || !finishedTask(task.State) ||
		!hasTrackerTag(task.Tags) || filepath.Clean(task.Path) != s.Folder || task.Content != ep.Content ||
		s.Folder == root || ep.Content == s.Folder || !inside(root, s.Folder) || !inside(s.Folder, ep.Content) || !inside(ep.Content, proof.Source) {
		return "retained", "qB 状态、标签或路径不符，已保留源文件"
	}
	files, err := c.request("torrents/files?hash="+ep.Hash, "", nil)
	if err != nil {
		a.offline(c, err)
		return "pending", "暂时无法核对 qB 文件列表"
	}
	if !matchesFiles(files, s.Folder, ep.Content, proof) {
		return "retained", "下载文件已变化或有其他视频，已保留源文件"
	}
	if ctx.Err() != nil {
		return "pending", "等待重新核对"
	}
	// Serialize against removal/edit operations for the final handoff.
	a.mu.Lock()
	current, e := a.get(s.ID)
	if e != nil || current.State == "removed" || current.Folder != s.Folder || a.client != c {
		a.mu.Unlock()
		return "pending", "订阅或连接已变化，稍后复核"
	}
	v := current.Episodes[ep.Num]
	if v == nil || v.Status != "done" || v.Cloud != "ready" || v.Cleanup != "pending" || !v.Managed || v.Hash != ep.Hash || v.Content != ep.Content || v.Receipt == nil || *v.Receipt != *proof {
		a.mu.Unlock()
		return "retained", "分集记录已变化，已保留源文件"
	}
	form := url.Values{"hashes": {ep.Hash}, "deleteFiles": {"true"}}
	_, err = c.request("torrents/delete", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	a.mu.Unlock()
	if err != nil {
		a.offline(c, err)
		return "pending", "清理结果待确认，稍后复核"
	}
	// qB acknowledges deletion asynchronously. Never unlink a leftover path ourselves.
	for i := 0; i < 5; i++ {
		select {
		case <-ctx.Done():
			return "pending", "稍后确认清理结果"
		case <-time.After(200 * time.Millisecond):
		}
		t, e := c.lookup(ep.Hash)
		if e != nil {
			a.offline(c, e)
			break
		}
		if t == nil && sourceGone(proof.Source) {
			return "done", ""
		}
	}
	return "pending", "等待 qB 完成清理"
}

func sourceGone(path string) bool { _, err := os.Lstat(path); return os.IsNotExist(err) }
func finishedTask(state string) bool {
	switch state {
	case "uploading", "stalledUP", "pausedUP", "queuedUP", "forcedUP", "stoppedUP":
		return true
	}
	return false
}
func absentResult(path string) (string, string) {
	if sourceGone(path) {
		return "done", ""
	}
	return "retained", "qB 任务已不存在，未直接删除残留文件"
}
func overlaps(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	if err == nil && filepath.IsLocal(rel) {
		return true
	}
	rel, err = filepath.Rel(b, a)
	return err == nil && filepath.IsLocal(rel)
}
func hasTrackerTag(tags string) bool {
	for _, tag := range strings.Split(tags, ",") {
		if strings.TrimSpace(tag) == "AnimeTracker" {
			return true
		}
	}
	return false
}
func matchesFiles(raw []byte, folder, content string, proof *cloud.Receipt) bool {
	var files []struct {
		Name     string
		Size     int64
		Progress float64
	}
	if json.Unmarshal(raw, &files) != nil || len(files) == 0 {
		return false
	}
	found := false
	for _, f := range files {
		if !filepath.IsLocal(f.Name) || f.Progress != 1 {
			return false
		}
		path := filepath.Join(folder, f.Name)
		if !inside(content, path) {
			return false
		}
		if real, err := filepath.EvalSymlinks(path); err != nil || real != path {
			return false
		}
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() != f.Size {
			return false
		}
		if path == proof.Source {
			if found || st.Size() != proof.SourceSize || st.ModTime().UnixNano() != proof.Modified {
				return false
			}
			found = true
		} else if video(path) {
			return false
		}
	}
	return found
}
