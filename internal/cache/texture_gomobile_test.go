//go:build android || ios || mobile

package cache

import "fyne.io/fyne/v2/internal/driver/mobile/gl"

func testTexture(id uint32) TextureType {
	return gl.Texture{Value: id}
}
