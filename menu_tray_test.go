package fyne

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type trayDriver struct {
	Driver
	refreshed []*Menu
}

func (d *trayDriver) AllWindows() []Window          { return nil }
func (d *trayDriver) RefreshSystemTrayMenu(m *Menu) { d.refreshed = append(d.refreshed, m) }

type trayApp struct {
	App
	driver Driver
}

func (a *trayApp) Driver() Driver { return a.driver }

func TestMenu_RefreshReachesTheTray(t *testing.T) {
	previous := CurrentApp()
	defer SetCurrentApp(previous)
	d := &trayDriver{}
	SetCurrentApp(&trayApp{driver: d})

	m := NewMenu("tray")
	m.Refresh()
	assert.Equal(t, []*Menu{m}, d.refreshed)
}
