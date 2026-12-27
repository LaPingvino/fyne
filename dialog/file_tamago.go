//go:build tamago || (noos && !windows) || plan9

package dialog

import "fyne.io/fyne/v2"

func getFavoriteLocations() (map[string]fyne.ListableURI, error) {
	return map[string]fyne.ListableURI{}, nil
}
