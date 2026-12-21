//go:build !no_glfw && !mobile && !wasm && !test_web_driver

package glfw

// These tests need the driver that TestMain runs, so they share its build tags.

import (
	"os/exec"
	"runtime"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInitGLFW_NoDisplay starts the driver without a usable display: the process
// must exit with a message rather than panic on the next GLFW call.
func TestInitGLFW_NoDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the display is chosen through environment variables on Linux only")
	}

	noDisplay := []string{"DISPLAY=", "WAYLAND_DISPLAY=", "XDG_SESSION_TYPE=", "FYNE_PLATFORM="}
	for name, env := range map[string][]string{
		"no display": noDisplay,
		// GLFW reports this as a platform error, which the binding only logs.
		"unreachable Wayland": append(noDisplay, "FYNE_PLATFORM=wayland", "WAYLAND_DISPLAY=fyne-test-missing-display"),
	} {
		t.Run(name, func(t *testing.T) {
			out, err := startTestHelper(t, "init", env...)
			var exit *exec.ExitError
			require.ErrorAs(t, err, &exit, out)
			assert.Equal(t, 1, exit.ExitCode(), out)
			assert.Contains(t, out, "failed to initialise GLFW")
			assert.NotContains(t, out, "panic")
		})
	}
}

// TestCreateGLFWWindow_FormatUnavailable asks for a pixel format that the platform
// does not offer: the binding panics for that, which must become an error.
func TestCreateGLFWWindow_FormatUnavailable(t *testing.T) {
	var win *glfw.Window
	var err error
	runOnMain(func() {
		glfw.WindowHint(glfw.Stereo, glfw.True)
		defer glfw.WindowHint(glfw.Stereo, glfw.False)

		win, err = createGLFWWindow(10, 10, "Stereo")
		if win != nil {
			win.Destroy()
		}
	})
	if win != nil {
		t.Skip("this platform offers stereo rendering")
	}

	var glfwErr *glfw.Error
	require.ErrorAs(t, err, &glfwErr)
	assert.Equal(t, glfw.FormatUnavailable, glfwErr.Code)
}
