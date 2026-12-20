//go:build wasm || test_web_driver

package cache

import "github.com/fyne-io/gl-js"

func testTexture(_ uint32) TextureType {
	return gl.NoTexture
}
