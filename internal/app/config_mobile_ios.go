//go:build !ci && ios && !mobile && !noos && !tinygo

package app

import (
	"path/filepath"
	"unsafe"
)

/*
#include <stdlib.h>

char *documentsPath(void);
*/
import "C"

func rootConfigDir() string {
	root := C.documentsPath()
	if root == nil {
		return "fyne"
	}
	defer C.free(unsafe.Pointer(root))
	return filepath.Join(C.GoString(root), "fyne")
}
