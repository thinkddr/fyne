//go:build ios

package mobile

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation

#import <stdlib.h>
#import <stdbool.h>

void iosDeletePath(const char* path);
bool iosExistsPath(const char* path);
void* iosParseUrl(const char* url);
void iosReleaseObj(void* obj);
bool iosCanReadURL(void* url);
void* iosReadFromURL(void* url, int* len);

void* iosOpenFileWriter(void* url, bool truncate);
void iosCloseFileWriter(void* handle);
int iosWriteToFile(void* handle, const void* bytes, int len);
*/
import "C"

import (
	"errors"
	"io"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/storage/repository"
)

type secureReadCloser struct {
	url    unsafe.Pointer
	closer func()

	data   []byte
	offset int
}

// Declare conformity to ReadCloser interface
var _ io.ReadCloser = (*secureReadCloser)(nil)

func (s *secureReadCloser) Read(p []byte) (int, error) {
	if s.data == nil {
		var length C.int
		bytes := C.iosReadFromURL(s.url, &length)
		if length < 0 {
			return 0, errors.New("failed to read file content")
		}
		if bytes != nil {
			defer C.free(bytes)
			s.data = C.GoBytes(bytes, length)
		} else {
			s.data = []byte{}
		}
	}

	count := len(p)
	remain := len(s.data) - s.offset
	var err error
	if count >= remain {
		count = remain
		err = io.EOF
	}

	copy(p[:count], s.data[s.offset:s.offset+count])
	s.offset += count
	return count, err
}

func (s *secureReadCloser) Close() error {
	if s.url != nil {
		C.iosReleaseObj(s.url)
		s.url = nil
	}
	if s.closer != nil {
		closer := s.closer
		s.closer = nil
		closer()
	}
	return nil
}

type secureWriteCloser struct {
	handle unsafe.Pointer
	closer func()

	offset int
}

// Declare conformity to WriteCloser interface
var _ io.WriteCloser = (*secureWriteCloser)(nil)

func (s *secureWriteCloser) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	buf := C.CBytes(p)
	defer C.free(buf)

	count := int(C.iosWriteToFile(s.handle, buf, C.int(len(p))))
	if count < 0 {
		return 0, errors.New("failed to write file content")
	}
	s.offset += count

	return count, nil
}

func (s *secureWriteCloser) Close() error {
	if s.handle != nil {
		C.iosCloseFileWriter(s.handle)
		s.handle = nil
	}
	if s.closer != nil {
		closer := s.closer
		s.closer = nil
		closer()
	}
	return nil
}

func deleteURI(u fyne.URI) error {
	if u.Scheme() != "file" {
		return errors.New("cannot delete from " + u.Scheme() + " scheme on iOS")
	}

	cStr := C.CString(u.Path())
	defer C.free(unsafe.Pointer(cStr))

	C.iosDeletePath(cStr)
	return nil
}

func existsURI(u fyne.URI) (bool, error) {
	if u.Scheme() != "file" {
		return true, errors.New("cannot check existence of " + u.Scheme() + " scheme on iOS")
	}

	cStr := C.CString(u.Path())
	defer C.free(unsafe.Pointer(cStr))

	exists := C.iosExistsPath(cStr)
	return bool(exists), nil
}

func nativeFileOpen(f *fileOpen) (io.ReadCloser, error) {
	if f.uri == nil || f.uri.String() == "" {
		return nil, nil
	}

	cStr := C.CString(f.uri.String())
	defer C.free(unsafe.Pointer(cStr))

	url := C.iosParseUrl(cStr)
	if url == nil {
		return nil, storage.ErrNotExists
	}
	if !bool(C.iosCanReadURL(url)) {
		C.iosReleaseObj(url)
		return nil, storage.ErrNotExists
	}

	fileStruct := &secureReadCloser{url: url, closer: f.done}
	return fileStruct, nil
}

func nativeFileSave(f *fileSave, truncate bool) (io.WriteCloser, error) {
	if f.uri == nil || f.uri.String() == "" {
		return nil, nil
	}

	cStr := C.CString(f.uri.String())
	defer C.free(unsafe.Pointer(cStr))

	url := C.iosParseUrl(cStr)
	if url == nil {
		return nil, errors.New("failed to parse file URL: " + f.uri.String())
	}
	defer C.iosReleaseObj(url)

	handle := C.iosOpenFileWriter(url, C.bool(truncate))
	if handle == nil {
		return nil, errors.New("failed to open file for writing: " + f.uri.String())
	}
	fileStruct := &secureWriteCloser{handle: handle, closer: f.done}
	return fileStruct, nil
}

func registerRepository(d *driver) {
	repo := &mobileFileRepo{}
	repository.Register("file", repo)
}
