package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type streamInfo struct {
	Codec string `json:"codec_name"`
	Type  string `json:"codec_type"`
	Pixel string `json:"pix_fmt"`
	Tags  struct{ Language, Title string }
}

func mediaCmd(ctx context.Context, dir, exe string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	// Do not pass service credentials to media decoders.
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + dir}
	return cmd
}

func PrepareMP4(ctx context.Context, file, tmp, language string, spaceOK func() bool) (string, error) {
	args := []string{"-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,webm,avi,mpegts,mpeg,flv,asf"}
	probe := append([]string{}, args...)
	probe = append(probe, "-show_entries", "stream=codec_name,codec_type,pix_fmt:stream_tags=language,title", "-of", "json", file)
	raw, err := mediaCmd(ctx, tmp, "ffprobe", probe...).Output()
	var info struct{ Streams []streamInfo }
	if err != nil || json.Unmarshal(raw, &info) != nil {
		return "", errors.New("视频探测失败，请检查文件完整性与格式")
	}
	var video, audio streamInfo
	var subs []streamInfo
	for _, stream := range info.Streams {
		switch stream.Type {
		case "video":
			if video.Codec == "" {
				video = stream
			}
		case "audio":
			if audio.Codec == "" {
				audio = stream
			}
		case "subtitle":
			subs = append(subs, stream)
		}
	}
	if video.Codec == "" {
		return "", errors.New("文件不含视频轨道")
	}
	copyVideo := video.Codec == "h264" && video.Pixel == "yuv420p" && len(subs) == 0
	copyAudio := audio.Codec == "" || audio.Codec == "aac"
	if copyVideo && copyAudio && strings.EqualFold(filepath.Ext(file), ".mp4") {
		return file, nil
	}
	if !spaceOK() {
		return "", errors.New("服务器空间不足，暂缓转换")
	}
	args = append(args, "-nostdin", "-threads", "2", "-i", file, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn")
	if len(subs) > 0 {
		// Use a fixed name in a private directory instead of interpolating
		// untrusted release names in FFmpeg filter syntax.
		index, best := -1, -1
		for j, sub := range subs {
			switch sub.Codec {
			case "ass", "ssa", "subrip", "mov_text", "webvtt":
			default:
				continue
			}
			tag := strings.ToLower(sub.Tags.Language + " " + sub.Tags.Title)
			score := 0
			if strings.Contains(tag, "chi") || strings.Contains(tag, "zho") || strings.Contains(tag, "zh-") || SubtitleLabel(tag) != "" {
				score = 1
			}
			if language == "" {
				language = "简中"
			}
			if SubtitleLabel(tag) == language {
				score = 2
			}
			if score > best {
				index, best = j, score
			}
		}
		if index < 0 {
			return "", errors.New("仅检测到不支持的内嵌字幕，请选择硬字幕版本")
		}
		if os.Symlink(file, filepath.Join(tmp, "source")) != nil {
			return "", errors.New("无法准备内嵌字幕")
		}
		args = append(args, "-vf", fmt.Sprintf("subtitles=source:si=%d", index))
	}
	if copyVideo {
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args, "-c:v", "libx264", "-threads", "2", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p")
	}
	if copyAudio {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ac", "2")
	}
	fileOut := filepath.Join(tmp, "play.mp4")
	args = append(args, "-movflags", "+faststart", "-map_metadata", "-1", fileOut)
	if err := mediaCmd(ctx, tmp, "ffmpeg", args...).Run(); err != nil {
		return "", errors.New("FFmpeg 转换失败，请核对格式、字幕和剩余容量")
	}
	return fileOut, nil
}
