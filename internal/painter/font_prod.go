//go:build !ci && !test

package painter

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/go-text/typesetting/fontscan"

	"fyne.io/fyne/v2/internal/goos"
)

func loadSystemFonts(fm *fontscan.FontMap) error {
	cacheDir := ""
	switch runtime.GOOS {
	case goos.Android:
		parent := os.Getenv("FILESDIR")
		cacheDir = filepath.Join(parent, "fontcache")
	case goos.Plan9:
		// where truetypefs(4) looks, and beside it for what it cannot read
		return loadFontFolders(fm, "/lib/font/ttf", "/lib/font/otf")
	}

	return fm.UseSystemFonts(cacheDir)
}
