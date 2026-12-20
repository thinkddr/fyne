//go:build !no_glfw && !mobile && !darwin

package glfw

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWindow_FullScreenWithoutMonitor(t *testing.T) {
	w := createWindow("No monitor")
	defer w.Close()

	var fullScreenOn *monitor
	runOnMain(func() {
		w.doApplyFullScreen(nil, true) // getMonitorForWindow found no monitor
		fullScreenOn = w.viewport.GetMonitor()
	})
	assert.Nil(t, fullScreenOn)
}
