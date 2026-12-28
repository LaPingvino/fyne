package painter

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-text/typesetting/fontscan"
)

// loadFontFolders adds the TrueType and OpenType fonts right in some
// folders, for a system whose fonts fontscan does not know the place of.
// A file that is no font is passed over; it is an error if none is left.
func loadFontFolders(fm *fontscan.FontMap, dirs ...string) error {
	found := false
	for _, dir := range dirs {
		files, _ := os.ReadDir(dir) // in name order; none if there is no folder
		for _, f := range files {
			switch strings.ToLower(filepath.Ext(f.Name())) {
			case ".ttf", ".otf", ".ttc":
			default:
				continue
			}
			path := filepath.Join(dir, f.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if fm.AddFont(bytes.NewReader(data), path, "") == nil {
				found = true
			}
		}
	}
	if !found {
		return errors.New("no fonts found")
	}
	return nil
}
