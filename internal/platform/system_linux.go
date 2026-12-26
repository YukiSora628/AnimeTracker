package platform

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func LocalPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && !strings.ContainsRune(path, 0)
}
func ChooseDownloadFolder(string) (string, error) {
	return "", errors.New("请在服务器配置下载目录")
}
func ShellOpen(string) error { return errors.New("请使用网页播放") }
func Autostart(bool) error   { return errors.New("请通过 systemd 管理服务") }

// A separate key per data directory. Tests use only the ephemeral process key.
var vaultKey = func() []byte { b := make([]byte, 32); rand.Read(b); return b }()

func OpenVault(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := filepath.Join(dir, "vault.key")
	key, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(dir, "tracker.db")); !errors.Is(err, os.ErrNotExist) {
			return errors.New("existing database is missing vault.key")
		}
		f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		if _, e = f.Write(vaultKey); e != nil {
			return e
		}
		return f.Sync()
	}
	if err != nil || len(key) != 32 {
		return errors.New("invalid vault.key")
	}
	vaultKey = key
	return nil
}
func Protect(b []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(vaultKey)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	if encrypt {
		return g.Seal(nil, nil, b, nil), nil
	}
	return g.Open(nil, nil, b, nil)
}
func FreeSpace(dir string) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0
	}
	return int64(st.Bavail) * st.Bsize
}
