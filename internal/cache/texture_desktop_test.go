//go:build !android && !ios && !mobile && !wasm && !test_web_driver

package cache

func testTexture(id uint32) TextureType {
	return TextureType(id)
}
