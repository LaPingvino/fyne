//go:build !noos && !tinygo && !android && !ios && !mobile

package app

import (
	"os"
	"path/filepath"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/goos"
)

func rootCacheDir(a fyne.App) string {
	desktopCache, _ := os.UserCacheDir()
	if desktopCache != "" && runtime.GOOS == goos.Plan9 {
		_ = os.MkdirAll(desktopCache, 0o700) // $home/lib/cache: a new user has none
	}
	return filepath.Join(desktopCache, "fyne", a.UniqueID())
}
