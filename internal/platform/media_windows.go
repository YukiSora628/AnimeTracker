package platform

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func ShellOpen(path string) error {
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

func LocalPath(path string) bool {
	return filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2 && !strings.Contains(path[2:], ":")
}
