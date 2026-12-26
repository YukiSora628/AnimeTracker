package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolderStartingPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "测试 目录")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{root, filepath.Join(root, "暂不存在", "Anime")} {
		if got := existingParent(v); got != root {
			t.Fatalf("got %q", got)
		}
	}
	for _, v := range []string{"", "relative", `C:relative`, `\\server\share`, "//server/share", `\\?\C:\notes`} {
		if LocalRoot(v) || existingParent(v) != "" {
			t.Fatalf("not a local root: %q", v)
		}
	}
}
