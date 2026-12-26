package platform

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func Protect(b []byte, encrypt bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("数据为空")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var e error
	if encrypt {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, errors.New("无法保护或读取数据，请使用原 Windows 账户")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}
func Autostart(enabled bool) error {
	key, _, e := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer key.Close()
	if !enabled {
		e = key.DeleteValue("AnimeTracker")
		if e == registry.ErrNotExist {
			return nil
		}
		return e
	}
	path, e := os.Executable()
	if e != nil {
		return e
	}
	return key.SetStringValue("AnimeTracker", `"`+path+`" -silent`)
}
