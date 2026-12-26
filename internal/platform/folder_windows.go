package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	createCOMInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	parseShellItem    = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
	windowTitle       = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowTextW")
)

// IFileOpenDialog inherits IUnknown, IModalWindow and IFileDialog.
// Name only the calls used here, preserving their native vtable order.
type openDialog struct {
	vt *struct {
		_                      [2]uintptr
		release, show          uintptr
		_                      [5]uintptr
		setOptions, getOptions uintptr
		_                      uintptr
		setFolder              uintptr
		_                      [4]uintptr
		setTitle               uintptr
		_                      [2]uintptr
		getResult              uintptr
	}
}
type shellItem struct {
	vt *struct {
		_              [2]uintptr
		release        uintptr
		_              [2]uintptr
		getDisplayName uintptr
	}
}

func existingParent(root string) string {
	if !LocalRoot(root) {
		return ""
	}
	for path := filepath.Clean(root); ; {
		if info, e := os.Stat(path); e == nil && info.IsDir() {
			return path
		}
		parent := filepath.Dir(path)
		if path == parent {
			return ""
		}
		path = parent
	}
}

// Only make the requesting browser window modal, never an unrelated app.
func trackerOwner() uintptr {
	h := windows.GetForegroundWindow()
	if h != 0 {
		var title [512]uint16
		windowTitle.Call(uintptr(h), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		if strings.Contains(windows.UTF16ToString(title[:]), "AnimeTracker") {
			return uintptr(h)
		}
	}
	return 0
}
func dialogError(hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return fmt.Errorf("无法使用 Windows 文件夹选择器（0x%08X），可手动填写路径", uint32(hr))
}
func (d *openDialog) startAt(path string) {
	if path == "" {
		return
	}
	ptr, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return
	}
	iid, _ := windows.GUIDFromString("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
	var item *shellItem
	hr, _, _ := parseShellItem.Call(uintptr(unsafe.Pointer(ptr)), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 || item == nil {
		return
	}
	defer syscall.SyscallN(item.vt.release, uintptr(unsafe.Pointer(item)))
	syscall.SyscallN(d.vt.setFolder, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(item)))
}
func ChooseDownloadFolder(root string) (string, error) {
	const (
		clsctxInprocServer = 1
		fosNoChangeDir     = 0x8
		fosPickFolders     = 0x20
		fosForceFileSystem = 0x40
		fosPathMustExist   = 0x800
		fosDontAddToRecent = 0x02000000
		sigdnFileSysPath   = 0x80058000
		cancelled          = 0x800704c7
	)
	initial := existingParent(root)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE means this thread was already initialized as an STA.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return "", errors.New("无法初始化 Windows 文件夹选择器，请手动填写路径")
	}
	defer windows.CoUninitialize()
	cls, _ := windows.GUIDFromString("{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}")
	iid, _ := windows.GUIDFromString("{D57C7288-D4AD-4768-BE02-9D969532D960}")
	var d *openDialog
	hr, _, _ := createCOMInstance.Call(uintptr(unsafe.Pointer(&cls)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&d)))
	if err := dialogError(hr); err != nil {
		return "", err
	}
	self := uintptr(unsafe.Pointer(d))
	defer syscall.SyscallN(d.vt.release, self)
	var flags uint32
	hr, _, _ = syscall.SyscallN(d.vt.getOptions, self, uintptr(unsafe.Pointer(&flags)))
	if err := dialogError(hr); err != nil {
		return "", err
	}
	flags |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir | fosDontAddToRecent
	hr, _, _ = syscall.SyscallN(d.vt.setOptions, self, uintptr(flags))
	if err := dialogError(hr); err != nil {
		return "", err
	}
	title, _ := windows.UTF16PtrFromString("选择新追番的下载根目录 · AnimeTracker")
	syscall.SyscallN(d.vt.setTitle, self, uintptr(unsafe.Pointer(title)))
	d.startAt(initial)
	hr, _, _ = syscall.SyscallN(d.vt.show, self, trackerOwner())
	if uint32(hr) == cancelled {
		return "", nil
	}
	if err := dialogError(hr); err != nil {
		return "", err
	}
	var result *shellItem
	hr, _, _ = syscall.SyscallN(d.vt.getResult, self, uintptr(unsafe.Pointer(&result)))
	if err := dialogError(hr); err != nil {
		return "", err
	}
	defer syscall.SyscallN(result.vt.release, uintptr(unsafe.Pointer(result)))
	var name *uint16
	hr, _, _ = syscall.SyscallN(result.vt.getDisplayName, uintptr(unsafe.Pointer(result)), sigdnFileSysPath, uintptr(unsafe.Pointer(&name)))
	if err := dialogError(hr); err != nil {
		return "", err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	path := windows.UTF16PtrToString(name)
	if !LocalRoot(path) {
		return "", errors.New("请选择本机磁盘上的文件夹")
	}
	return path, nil
}
