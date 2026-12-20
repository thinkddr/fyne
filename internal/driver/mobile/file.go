package mobile

import (
	"io"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
	"fyne.io/fyne/v2/storage"
)

type fileOpen struct {
	io.ReadCloser
	uri  fyne.URI
	done func()
}

func (f *fileOpen) URI() fyne.URI {
	return f.uri
}

func fileReaderForURI(u fyne.URI) (fyne.URIReadCloser, error) {
	file := &fileOpen{uri: u}
	read, err := nativeFileOpen(file)
	if read == nil {
		return nil, err
	}
	file.ReadCloser = read
	return file, err
}

func mobileFilter(filter storage.FileFilter) *app.FileFilter {
	mobile := &app.FileFilter{}

	if f, ok := filter.(*storage.MimeTypeFileFilter); ok {
		mobile.MimeTypes = f.MimeTypes
	} else if f, ok := filter.(*storage.ExtensionFileFilter); ok {
		mobile.Extensions = f.Extensions
	} else if filter != nil {
		fyne.LogError("Custom filter types not supported on mobile", nil)
	}

	return mobile
}

// onMain delivers a picker result on the Fyne main goroutine. The platform reports a
// pick on a thread of its own (a goroutine on Android, so that opening a cloud
// document does not block the UI thread; the UI thread on iOS) and callbacks update
// widgets.
func onMain[T any](callback func(T, error)) func(T, error) {
	return func(result T, err error) {
		fyne.Do(func() {
			callback(result, err)
		})
	}
}

type hasOpenPicker interface {
	ShowFileOpenPicker(func(string, func()), *app.FileFilter)
}

// ShowFileOpenPicker loads the native file open dialog and returns the chosen file path via the callback func.
func ShowFileOpenPicker(callback func(fyne.URIReadCloser, error), filter storage.FileFilter) {
	callback = onMain(callback)
	drv := fyne.CurrentApp().Driver().(*driver)
	if a, ok := drv.app.(hasOpenPicker); ok {
		a.ShowFileOpenPicker(func(uri string, closer func()) {
			if uri == "" {
				callback(nil, nil)
				return
			}
			f, err := fileReaderForURI(nativeURI(uri))
			if f != nil {
				f.(*fileOpen).done = closer
			}
			callback(f, err)
		}, mobileFilter(filter))
	}
}

// ShowFileOpenPickerMultiple is ShowFileOpenPicker allowing several files. Where the
// system picker cannot (iOS today) it returns one. Cancelling calls back with nil.
func ShowFileOpenPickerMultiple(callback func([]fyne.URIReadCloser, error), filter storage.FileFilter) {
	callback = onMain(callback)
	drv := fyne.CurrentApp().Driver().(*driver)
	a, ok := drv.app.(hasOpenPicker)
	if !ok {
		return
	}
	mf := mobileFilter(filter)
	mf.Multiple = true
	a.ShowFileOpenPicker(func(uris string, closer func()) {
		if uris == "" {
			callback(nil, nil)
			return
		}
		var files []fyne.URIReadCloser
		for _, uri := range strings.Split(uris, "\n") {
			f, err := fileReaderForURI(nativeURI(uri))
			if err != nil {
				for _, open := range files {
					_ = open.Close()
				}
				if closer != nil {
					closer()
				}
				callback(nil, err)
				return
			}
			files = append(files, f)
		}
		files[len(files)-1].(*fileOpen).done = closer // one security scope for the whole pick
		callback(files, nil)
	}, mf)
}

// ShowFolderOpenPicker loads the native folder open dialog and calls back the chosen directory path as a ListableURI.
func ShowFolderOpenPicker(callback func(fyne.ListableURI, error)) {
	callback = onMain(callback)
	filter := storage.NewMimeTypeFileFilter([]string{"application/x-directory"})
	drv := fyne.CurrentApp().Driver().(*driver)
	if a, ok := drv.app.(hasOpenPicker); ok {
		a.ShowFileOpenPicker(func(path string, _ func()) {
			if path == "" {
				callback(nil, nil)
				return
			}

			uri, err := storage.ParseURI(path)
			if err != nil {
				callback(nil, err)
				return
			}

			callback(listerForURI(uri))
		}, mobileFilter(filter))
	}
}

type fileSave struct {
	io.WriteCloser
	uri  fyne.URI
	done func()
}

func (f *fileSave) URI() fyne.URI {
	return f.uri
}

func fileWriterForURI(u fyne.URI, truncate bool) (fyne.URIWriteCloser, error) {
	file := &fileSave{uri: u}
	write, err := nativeFileSave(file, truncate)
	if write == nil {
		return nil, err
	}
	file.WriteCloser = write
	return file, err
}

type hasSavePicker interface {
	ShowFileSavePicker(func(string, func()), *app.FileFilter, string)
}

// ShowFileSavePicker loads the native file save dialog and returns the chosen file path via the callback func.
func ShowFileSavePicker(callback func(fyne.URIWriteCloser, error), filter storage.FileFilter, filename string) {
	callback = onMain(callback)
	drv := fyne.CurrentApp().Driver().(*driver)
	if a, ok := drv.app.(hasSavePicker); ok {
		a.ShowFileSavePicker(func(path string, closer func()) {
			if path == "" {
				callback(nil, nil)
				return
			}

			uri, err := storage.ParseURI(path)
			if err != nil {
				callback(nil, err)
				return
			}

			// TODO: does the save dialog want to truncate by default?
			f, err := fileWriterForURI(uri, true)
			if f != nil {
				f.(*fileSave).done = closer
			}
			callback(f, err)
		}, mobileFilter(filter), filename)
	}
}
