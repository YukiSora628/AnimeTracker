package tracker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"animetracker/internal/cloud"
	"animetracker/internal/media"
)

func (a *App) wakeUploader() {
	if a.server != nil {
		select {
		case a.server.wake <- struct{}{}:
		default:
		}
	}
}

// A completed qB task and a playable OSS object are separate durable states.
// Interrupted jobs are picked up by the single worker on restart.
func (a *App) uploadLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil && (a.cleanupNext(ctx) || a.uploadNext(ctx)) {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-a.server.wake:
		}
	}
}
func (a *App) nextVideo() (*Show, *Episode, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	shows, err := a.all()
	if err != nil {
		return nil, nil, err
	}
	for i := range shows {
		s := &shows[i]
		if s.State == "removed" {
			continue
		}
		nums := []int{}
		for n, ep := range s.Episodes {
			if ep.Status == "done" && ep.Cloud != "ready" && ep.CloudRetry <= time.Now().Unix() {
				nums = append(nums, n)
			}
		}
		if len(nums) == 0 {
			continue
		}
		sort.Ints(nums)
		ep := s.Episodes[nums[0]]
		ep.Cloud, ep.CloudError, ep.CloudRetry = "preparing", "", 0
		return s, ep, a.put(s)
	}
	return nil, nil, nil
}

func (a *App) cloudState(s *Show, ep *Episode, state, msg string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	current, err := a.get(s.ID)
	if err != nil {
		return err
	}
	v := current.Episodes[ep.Num]
	if v == nil || v.Hash != ep.Hash || v.Content != ep.Content || current.State == "removed" || v.Status != "done" {
		return errors.New("任务已变更")
	}
	v.Cloud, v.CloudError = state, msg
	if state == "failed" {
		v.CloudRetry = time.Now().Add(30 * time.Minute).Unix()
		a.log(s.Name, fmt.Sprintf("第 %d 集网页视频处理失败，30 分钟后重试 · %s", ep.Num, msg))
	}
	if state == "ready" {
		if ep.Receipt == nil {
			return errors.New("缺少上传校验记录")
		}
		v.Receipt = ep.Receipt
		if v.Managed {
			v.Cleanup = "pending"
		} else {
			v.Cleanup, v.CleanupError = "retained", "保留已有 qB 任务和源文件"
		}
	}
	if err := a.put(current); err != nil {
		return err
	}
	if state == "ready" {
		a.log(s.Name, fmt.Sprintf("第 %d 集已存入 OSS 并通过校验", ep.Num))
	}
	return nil
}
func (a *App) uploadNext(ctx context.Context) bool {
	s, ep, err := a.nextVideo()
	if err != nil || s == nil {
		return false
	}
	job, cancel := context.WithTimeout(ctx, 8*time.Hour)
	defer cancel()
	err = a.publish(job, s, ep)
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		return a.cloudState(s, ep, "failed", err.Error()) == nil
	}
	return a.cloudState(s, ep, "ready", "") == nil
}
func (a *App) publish(ctx context.Context, s *Show, ep *Episode) error {
	root := a.server.qb.Root
	if !inside(root, s.Folder) || ep.Content == "" || !inside(s.Folder, ep.Content) || !inside(root, ep.Content) {
		return errors.New("请核对 qB 下载目录与订阅目录，拒绝上传目录外的文件")
	}
	file, err := resolveVideoForRule(s.Folder, ep.Content, ep.Num, s.Rule)
	if err != nil || !inside(root, file) {
		return errors.New("未能唯一定位下载的视频文件")
	}
	tmp, err := os.MkdirTemp("", "tracker-*")
	if err != nil {
		return errors.New("创建视频工作目录失败")
	}
	defer os.RemoveAll(tmp)
	source, err := os.Stat(file)
	if err != nil {
		return errors.New("读取下载文件失败")
	}
	path, err := media.PrepareMP4(ctx, file, tmp, s.Language, a.server.spaceOK)
	if err != nil {
		return err
	}
	if err = a.cloudState(s, ep, "uploading", ""); err != nil {
		return err
	}
	receipt, err := cloud.Fingerprint(ctx, path)
	if err != nil {
		return errors.New("计算上传文件校验值失败")
	}
	receipt.Source, receipt.SourceSize, receipt.Modified = file, source.Size(), source.ModTime().UnixNano()
	key := objectKey(s, ep)
	if err := a.server.store.Put(ctx, key, path); err != nil {
		return err
	}
	if err := a.server.store.Verify(ctx, key, receipt); err != nil {
		return err
	}
	ep.Receipt = receipt
	return nil
}
