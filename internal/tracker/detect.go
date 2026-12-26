package tracker

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Read the conventional Windows profile. Never scan ports, infer a port from
// the torrent listener, or copy any of qB's authentication material.
func detectQB() (string, error) {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		return "", errors.New("未定位到 Windows 用户配置目录，请手动填写地址")
	}
	f, err := os.Open(filepath.Join(dir, "qBittorrent", "qBittorrent.ini"))
	if err != nil {
		return "", errors.New("找不到 qB 的默认配置文件，请手动填写 Web UI 地址")
	}
	defer f.Close()
	return parseWebUI(f)
}
func parseWebUI(r io.Reader) (string, error) {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 4096), 2<<20)
	section := ""
	legacy, current := map[string]string{}, map[string]string{}
	for scan.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scan.Text(), "\ufeff"))
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		target := current
		switch section {
		case "[webui]":
		case "[preferences]":
			if !strings.HasPrefix(key, `webui\`) {
				continue
			}
			target = legacy
			key = strings.TrimPrefix(key, `webui\`)
		default:
			continue
		}
		switch key {
		case "enabled", "port", `https\enabled`, "address":
			target[key] = strings.ToLower(strings.Trim(strings.TrimSpace(value), `"`))
		}
	}
	if scan.Err() != nil {
		return "", errors.New("读取 qB 配置失败，请手动填写")
	}
	if len(current) == 0 {
		current = legacy
	}
	if current["enabled"] != "true" && current["enabled"] != "1" {
		return "", errors.New("未检测到已启用的 Web UI，请先在 qB 中启用并应用设置")
	}
	if current[`https\enabled`] == "true" || current[`https\enabled`] == "1" {
		return "", errors.New("检测到 HTTPS，当前仅支持本机 HTTP Web UI")
	}
	switch current["address"] {
	case "", "*", "0.0.0.0", "127.0.0.1", "localhost":
	default:
		return "", errors.New("qB 未配置为监听本机 IPv4 回环地址")
	}
	port := current["port"]
	if port == "" {
		port = "8080"
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return "", errors.New("未读取到有效 Web UI 端口，请手动填写")
	}
	return fmt.Sprintf("http://127.0.0.1:%d", p), nil
}
