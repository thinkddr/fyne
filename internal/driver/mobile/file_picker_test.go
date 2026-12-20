package mobile

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2/internal/async"
)

// Android reports a pick on a goroutine of its own (opening a cloud document there
// keeps the UI thread clear of an ANR) and iOS on its UI thread: the callback, which
// updates widgets, must still run on the Fyne main goroutine.
func TestOnMain_DeliversOnMainGoroutine(t *testing.T) {
	type delivery struct {
		onMain bool
		result string
		err    error
	}
	delivered := make(chan delivery, 1)
	errPick := errors.New("pick failed")
	callback := onMain(func(result string, err error) {
		delivered <- delivery{async.IsMainGoroutine(), result, err}
	})

	go callback("content://picked", errPick)

	select {
	case got := <-delivered:
		assert.True(t, got.onMain, "the callback ran off the main goroutine")
		assert.Equal(t, "content://picked", got.result)
		assert.Equal(t, errPick, got.err)
	case <-time.After(5 * time.Second):
		t.Fatal("the callback was never delivered")
	}
}
