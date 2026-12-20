package cache

import (
	"fmt"
	"runtime"
	"testing"

	"fyne.io/fyne/v2"

	"github.com/stretchr/testify/assert"
)

func TestReleaseTree_FreesNowWhatWouldExpireLater(t *testing.T) {
	testClearAll()
	c := &dummyCanvas{}
	destroyed := 0
	rect := &dummyObject{}
	child := &dummyWidget{onDestroy: func() { destroyed++ }}
	parent := &dummyWidget{onDestroy: func() { destroyed++ }}
	kept := &dummyWidget{onDestroy: func() { destroyed++ }}
	Renderer(parent).(*dummyWidgetRenderer).objects = []fyne.CanvasObject{child, rect}
	Renderer(child)
	Renderer(kept)
	tree := &fyne.Container{Objects: []fyne.CanvasObject{parent, kept}}
	for _, o := range []fyne.CanvasObject{tree, parent, child, rect, kept} {
		SetCanvasForObject(o, c, nil)
	}
	SetTexture(rect, testTexture(1), c)
	SetTexture(kept, testTexture(2), c)

	k := Kept{}
	k.Keep(&fyne.Container{Objects: []fyne.CanvasObject{kept}})
	ReleaseTree(tree, k)

	assert.Equal(t, 2, destroyed)
	assert.False(t, IsRendered(parent))
	assert.False(t, IsRendered(child), "the walk goes down through cached renderers")
	assert.True(t, IsRendered(kept))
	assert.Nil(t, GetCanvasForObject(rect))
	assert.Equal(t, c, GetCanvasForObject(kept))
	var expired []fyne.CanvasObject
	RangeExpiredTexturesFor(c, func(o fyne.CanvasObject) { expired = append(expired, o) })
	assert.Equal(t, []fyne.CanvasObject{rect}, expired, "the textures of the tree are freed at the next clean, not a minute later")
}

func TestReleaseTree_CreatesNoRenderer(t *testing.T) {
	testClearAll()
	never := &dummyWidget{}
	ReleaseTree(&fyne.Container{Objects: []fyne.CanvasObject{never}}, nil)
	assert.False(t, IsRendered(never))
	assert.Equal(t, 0, renderers.Len())
}

// dummyObject is a canvas object that is neither a widget nor a container.
type dummyObject struct {
	fyne.CanvasObject
}

func TestReleaseTree_ForgetsTheScopeOfEveryObject(t *testing.T) {
	testClearAll()
	defer ResetThemeCaches()
	prim := &dummyObject{}
	wid := &dummyWidget{}
	Renderer(wid)
	inner := &fyne.Container{Objects: []fyne.CanvasObject{prim}}
	tree := &fyne.Container{Objects: []fyne.CanvasObject{inner, wid}}
	NewOverrideScope(nil).Apply(tree)
	for _, o := range []fyne.CanvasObject{prim, wid} {
		_, ok := overrides.Load(o)
		assert.True(t, ok)
	}

	ReleaseTree(tree, nil)
	for _, o := range []fyne.CanvasObject{tree, inner, prim, wid} {
		_, ok := overrides.Load(o)
		assert.False(t, ok, "a released object keeps the scope entry of the override it was under")
	}
}

func TestClean_DropsTheScopesOfCollectedObjects(t *testing.T) {
	testClearAll()
	defer ResetThemeCaches()
	overrides.m.Clear()
	scope := NewOverrideScope(nil)
	for range 100 {
		scope.Apply(&fyne.Container{Objects: []fyne.CanvasObject{&dummyObject{}}})
	}
	kept := &dummyObject{}
	scope.Apply(kept)
	runtime.GC()
	runtime.GC()

	tm := &timeMock{}
	tm.setTime(10, 0)
	lastClean = tm.createTime(9, 0)
	Clean(true)

	n := 0
	overrides.m.Range(func(any, any) bool { n++; return true })
	assert.Equal(t, 1, n, "the entries of collected objects are dropped on clean")
	_, ok := overrides.Load(kept)
	assert.True(t, ok)
	runtime.KeepAlive(kept)
}

func TestDropTexturesFor_DoesNotInvokeTextFree(t *testing.T) {
	testClearAll()
	c := &dummyCanvas{}
	other := &dummyCanvas{}
	obj := &dummyObject{}
	otherObj := &dummyObject{}

	freed := false
	ent := FontCacheEntry{Canvas: c}
	ent.Text = "hello"
	otherEnt := FontCacheEntry{Canvas: other}
	otherEnt.Text = "world"

	SetTexture(obj, testTexture(1), c)
	SetTexture(otherObj, testTexture(2), other)
	SetTextTexture(ent, testTexture(3), c, func() { freed = true })
	SetTextTexture(otherEnt, testTexture(4), other, func() {})

	DropTexturesFor(c)

	assert.False(t, freed, "DropTexturesFor must not invoke GL DeleteTexture against a destroyed context")
	_, ok := GetTexture(obj)
	assert.False(t, ok)
	_, ok = GetTextTexture(ent)
	assert.False(t, ok)
	_, ok = GetTexture(otherObj)
	assert.True(t, ok)
	_, ok = GetTextTexture(otherEnt)
	assert.True(t, ok)
}

func TestPurgeMemory_ClearsCachesAndExpiresTextures(t *testing.T) {
	testClearAll()
	c := &dummyCanvas{}
	obj := &dummyObject{}
	SetSvg("icon", nil, nil, 16, 16)
	SetFontMetrics("hello", 14, fyne.TextStyle{}, nil, "", fyne.NewSize(20, 14), 11)
	SetBlurKernel(4, []float32{1})
	SetTexture(obj, testTexture(1), c)
	textFreed := false
	ent := FontCacheEntry{Canvas: c}
	ent.Text = "sample"
	SetTextTexture(ent, testTexture(2), c, func() { textFreed = true })

	PurgeMemory()

	assert.Equal(t, 0, svgs.Len())
	assert.Equal(t, 0, fontSizeCache.Len())
	assert.Equal(t, 0, blurKernels.Len())
	assert.False(t, textFreed, "PurgeMemory must not call GL DeleteTexture off-context")

	var expired []fyne.CanvasObject
	RangeExpiredTexturesFor(c, func(o fyne.CanvasObject) { expired = append(expired, o) })
	assert.Equal(t, []fyne.CanvasObject{obj}, expired)
	assert.True(t, textFreed)
}

func TestRangeExpiredTexturesFor_CapsTextTextures(t *testing.T) {
	testClearAll()
	origCap := maxTextTextures
	maxTextTextures = 3
	defer func() { maxTextTextures = origCap }()

	tm := &timeMock{}
	c := &dummyCanvas{}
	freed := map[string]bool{}
	for i := range 6 {
		tm.setTime(10, i)
		refreshNow()
		ent := FontCacheEntry{Canvas: c}
		ent.Text = fmt.Sprintf("line-%d", i)
		text := ent.Text
		SetTextTexture(ent, testTexture(uint32(i+1)), c, func() { freed[text] = true })
	}

	// All 6 entries are still within ValidDuration, so only the cap trims the oldest 3.
	RangeExpiredTexturesFor(c, func(fyne.CanvasObject) {})

	assert.Equal(t, 3, textTextures.Len())
	assert.True(t, freed["line-0"])
	assert.True(t, freed["line-1"])
	assert.True(t, freed["line-2"])
	assert.False(t, freed["line-3"])
	assert.False(t, freed["line-4"])
	assert.False(t, freed["line-5"])
}
