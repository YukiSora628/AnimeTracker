package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func shellOpen(path string) error {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	verb, _ := windows.UTF16PtrFromString("open")
	if windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL) != nil {
		return errors.New("打开失败，请检查 Windows 文件关联和默认播放器")
	}
	return nil
}

func video(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mkv", ".webm", ".avi", ".mov", ".m4v", ".wmv", ".m2ts", ".mpg", ".mpeg", ".flv":
		return true
	}
	return false
}

// The UI supplies an ID and an episode number only. Resolve the target from
// the saved subscription or qB record, never from a browser-supplied path.
func localPath(path string) bool {
	return filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2 && !strings.Contains(path[2:], ":")
}
func inside(root, path string) bool {
	if !localPath(root) || !localPath(path) {
		return false
	}
	rel, e := filepath.Rel(root, path)
	if e != nil || !filepath.IsLocal(rel) {
		return false
	}
	realRoot, e := filepath.EvalSymlinks(root)
	if e != nil {
		return false
	}
	realPath, e := filepath.EvalSymlinks(path)
	if e != nil || !localPath(realPath) {
		return false
	}
	rel, e = filepath.Rel(realRoot, realPath)
	return e == nil && filepath.IsLocal(rel)
}
func resolveVideo(root, content string, n, offset int) (string, error) {
	return resolveVideoForRule(root, content, n, Rule{Offset: offset})
}
func resolveVideoForRule(root, content string, n int, rule Rule) (string, error) {
	localRule := Rule{Kind: rule.effectiveKind(), Offset: rule.Offset}
	missing := errors.New("没有找到这一集的本地视频，请打开目录核对")
	if !localPath(root) {
		return "", missing
	}
	dir := root
	specific := false
	if content != "" {
		if !inside(root, content) {
			return "", missing
		}
		stat, e := os.Stat(content)
		if e != nil {
			return "", missing
		}
		if !stat.IsDir() {
			if stat.Mode().IsRegular() && video(content) && stat.Size() > 0 {
				return content, nil
			}
			return "", missing
		}
		dir = content
		specific = !strings.EqualFold(filepath.Clean(content), filepath.Clean(root))
	}
	var matches, all []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && filepath.Dir(path) != filepath.Clean(dir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !video(path) || !d.Type().IsRegular() || !inside(root, path) {
			return nil
		}
		st, e := d.Info()
		if e != nil || st.Size() == 0 {
			return nil
		}
		all = append(all, path)
		num, reason := parseTitle(strings.TrimSuffix(d.Name(), filepath.Ext(path)), localRule)
		if reason == "" && num == n {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return "", missing
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if specific && len(all) == 1 {
		return all[0], nil
	}
	if len(matches) > 1 || specific && len(all) > 1 {
		return "", errors.New("找到多个可能的视频，请打开目录选择")
	}
	return "", missing
}

func (a *App) media(op string, i Input) (any, error) {
	a.mu.Lock()
	s, e := a.get(i.ID)
	if e != nil {
		a.mu.Unlock()
		return nil, e
	}
	c := a.client
	ep := s.Episodes[i.Num]
	if op == "watched" {
		defer a.mu.Unlock()
		if ep == nil || ep.Status != "done" {
			return nil, errors.New("请先下载本集")
		}
		ep.Watched = i.Watched
		return true, a.put(s)
	}
	a.mu.Unlock()
	if op == "open-folder" {
		path := s.Folder
		if !localPath(path) {
			return nil, errors.New("不是本地目录")
		}
		if st, err := os.Stat(path); err != nil || !st.IsDir() {
			return nil, errors.New("下载目录尚未创建或已移动")
		}
		return true, a.openLocal(path)
	}
	if ep == nil || ep.Status != "done" {
		return nil, errors.New("这一集还未下载完成")
	}
	root := ep.Actual
	if root == "" {
		root = s.Folder
	}
	content := ep.Content
	// Older records contain only the save directory. Ask qB for the exact
	// content path first, and fall back to local episode markers when offline.
	if c != nil && ep.Hash != "" && (content == "" || !inside(root, content)) {
		if t, err := c.lookup(ep.Hash); err == nil && t != nil {
			if t.Progress < 1 || t.State == "missingFiles" || t.State == "error" || strings.HasPrefix(t.State, "checking") {
				return nil, errors.New("请先在 qB 检查本集文件状态")
			}
			if t.Path != "" {
				root = t.Path
			}
			content = t.Content
		}
	}
	target, e := resolveVideoForRule(root, content, i.Num, s.Rule)
	if e != nil {
		return nil, e
	}
	if e = a.openLocal(target); e != nil {
		return nil, e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, e := a.get(i.ID)
	if e != nil {
		return nil, e
	}
	v := cur.Episodes[i.Num]
	if v == nil || v.Status != "done" || v.Hash != ep.Hash {
		return nil, errors.New("已打开视频，但分集记录已变化")
	}
	cur.LastPlayed = i.Num
	v.Actual = root
	v.Content = target
	if a.put(cur) != nil {
		return nil, errors.New("已打开视频，但保存观看记录失败")
	}
	return true, nil
}
