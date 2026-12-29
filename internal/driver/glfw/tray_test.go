//go:build !wasm && !test_web_driver

package glfw

import (
	"testing"

	"fyne.io/fyne/v2"

	"github.com/stretchr/testify/assert"
)

// Only the menu that the tray shows is drawn again, and without a tray nothing is.
func TestRefreshSystemTrayMenu(t *testing.T) {
	shown, other := fyne.NewMenu("tray"), fyne.NewMenu("other")
	var refreshed []*fyne.Menu
	d := &gLDriver{}

	d.RefreshSystemTrayMenu(shown) // no tray yet

	d.systrayMenu = shown
	d.refreshTray = func(m *fyne.Menu) { refreshed = append(refreshed, m) }
	d.RefreshSystemTrayMenu(other)
	assert.Empty(t, refreshed)

	d.RefreshSystemTrayMenu(shown)
	assert.Equal(t, []*fyne.Menu{shown}, refreshed)
}

// fyne.Menu.Refresh finds the driver by these methods: if one changes its name, the menu of
// the tray would stop updating without an error.
func TestDriverRefreshesTheTray(t *testing.T) {
	_, ok := any(&gLDriver{}).(interface{ RefreshSystemTrayMenu(*fyne.Menu) })
	assert.True(t, ok)
}
