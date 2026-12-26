package platform

import (
	"path/filepath"
)

func LocalRoot(root string) bool {
	return LocalPath(root) && filepath.Clean(root) != string(filepath.Separator)
}
