//go:build (android || ios || mobile) && (!wasm || !test_web_driver)

package gl

import (
	"testing"

	"fyne.io/fyne/v2/internal/driver/mobile/gl"
	"fyne.io/fyne/v2/test"
)

// fakeMobileGL answers the calls the mobile painter's Init makes. Any other call panics
// through the nil embedded Context, which is how a test learns Init started drawing.
type fakeMobileGL struct {
	gl.Context

	maxTexture    int
	staleErrors   int  // errors left over from earlier calls, until read
	failingLinks  int  // link checks to fail before they pass
	dropOnFailure bool // the worker drops GL calls from a failed link on (iOS backgrounded)
	dropOnBuffer  bool // the same, from the creation of a buffer on
	created       int  // programs created so far
}

func (f *fakeMobileGL) GetInteger(gl.Enum) int { return f.maxTexture }
func (f *fakeMobileGL) GetError() gl.Enum {
	if f.staleErrors > 0 {
		f.staleErrors--
		return 0x0502 // GL_INVALID_OPERATION
	}
	return 0
}
func (f *fakeMobileGL) Disable(gl.Enum)                   {}
func (f *fakeMobileGL) Enable(gl.Enum)                    {}
func (f *fakeMobileGL) CreateShader(gl.Enum) gl.Shader    { return gl.Shader{Value: 1} }
func (f *fakeMobileGL) ShaderSource(gl.Shader, string)    {}
func (f *fakeMobileGL) CompileShader(gl.Shader)           {}
func (f *fakeMobileGL) GetShaderInfoLog(gl.Shader) string { return "" }
func (f *fakeMobileGL) GetShaderi(gl.Shader, gl.Enum) int { return gl.True }
func (f *fakeMobileGL) CreateProgram() gl.Program {
	f.created++
	return gl.Program{Init: true, Value: 1}
}
func (f *fakeMobileGL) AttachShader(gl.Program, gl.Shader)  {}
func (f *fakeMobileGL) LinkProgram(gl.Program)              {}
func (f *fakeMobileGL) GetProgramInfoLog(gl.Program) string { return "" }
func (f *fakeMobileGL) UseProgram(gl.Program)               {}
func (f *fakeMobileGL) CreateBuffer() gl.Buffer {
	if f.dropOnBuffer {
		f.maxTexture = 0
	}
	return gl.Buffer{Value: 1}
}
func (f *fakeMobileGL) BindBuffer(gl.Enum, gl.Buffer)       {}
func (f *fakeMobileGL) BufferData(gl.Enum, []byte, gl.Enum) {}
func (f *fakeMobileGL) GetProgrami(gl.Program, gl.Enum) int {
	if f.failingLinks > 0 {
		f.failingLinks--
		if f.dropOnFailure {
			f.maxTexture = 0
		}
		return gl.False
	}
	return gl.True
}

type fakeContextProvider struct{ ctx gl.Context }

func (f *fakeContextProvider) RunWithContext(fn func()) { fn() }
func (f *fakeContextProvider) RescaleContext()          {}
func (f *fakeContextProvider) Context() any             { return f.ctx }

func newInitPainter(t *testing.T, ctx *fakeMobileGL) *painter {
	t.Helper()
	resetCompiledPrograms()
	initFailures = 0
	t.Cleanup(func() {
		resetCompiledPrograms()
		initFailures = 0
	})
	return NewPainter(test.NewCanvas(), &fakeContextProvider{ctx: ctx}).(*painter)
}

func TestMobileInit_StaleGLErrorsDoNotFailTheShaders(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096, staleErrors: 3}
	p := newInitPainter(t, ctx)
	p.Init()
	if !p.IsInitialized() {
		t.Fatal("an error left over from earlier GL calls failed the painter's Init")
	}
}

func TestMobileInit_TransientShaderFailureRetriesInsteadOfPanicking(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096, failingLinks: 1}
	p := newInitPainter(t, ctx)
	p.Init()
	if p.IsInitialized() {
		t.Fatal("Init reported success with a program that failed to link")
	}
	p.Init()
	if !p.IsInitialized() {
		t.Fatal("the next Init did not build the shaders again")
	}
}

func TestMobileInit_BackgroundedFailureIsNotCounted(t *testing.T) {
	// iOS suspends the app in the middle of Init: the worker drops GL calls, so the
	// link fails and GetInteger answers 0 from then on.
	ctx := &fakeMobileGL{failingLinks: 100, dropOnFailure: true}
	p := newInitPainter(t, ctx)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("a backgrounded Init panicked: %v", r)
		}
	}()
	for range maxInitFailures + 2 {
		ctx.maxTexture = 4096 // back in the foreground
		p.Init()
		if p.IsInitialized() {
			t.Fatal("Init reported success with a program that failed to link")
		}
	}
	if initFailures != 0 {
		t.Fatalf("counted %d failures while backgrounded, want none", initFailures)
	}
}

func TestMobileInit_PersistentShaderFailureStillPanics(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096, failingLinks: 1000}
	p := newInitPainter(t, ctx)
	for range maxInitFailures - 1 {
		p.Init()
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a shader that never builds did not stop the app")
		}
	}()
	p.Init()
}

func TestMobileInit_BuildsOnlyTheProgramEveryWindowUses(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096}
	p := newInitPainter(t, ctx)
	p.Init()
	if ctx.created != 1 {
		t.Fatalf("Init built %d programs, want only the one for text and images", ctx.created)
	}
	other := NewPainter(test.NewCanvas(), &fakeContextProvider{ctx: ctx}).(*painter)
	other.Init()
	if ctx.created != 1 {
		t.Fatal("a second window on the same context built its programs again")
	}
}

func TestMobileUseProgram_FailureWhileDrawingRetries(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096}
	p := newInitPainter(t, ctx)
	p.Init()

	ctx.failingLinks = 1
	if _, ok := p.useProgram(programArc); ok {
		t.Fatal("a program that failed to link was handed out")
	}
	if !p.IsInitialized() {
		t.Fatal("one program that failed undid the whole painter")
	}
	if _, ok := p.useProgram(programArc); !ok {
		t.Fatal("the next frame did not build the program again")
	}
}

func TestMobileUseProgram_BackgroundedAfterTheLinkIsNotKept(t *testing.T) {
	ctx := &fakeMobileGL{maxTexture: 4096}
	p := newInitPainter(t, ctx)
	p.Init()

	ctx.dropOnBuffer = true
	if _, ok := p.useProgram(programArc); ok {
		t.Fatal("kept a program whose buffer was never created")
	}
	ctx.maxTexture, ctx.dropOnBuffer = 4096, false // back in the foreground
	created := ctx.created
	if _, ok := p.useProgram(programArc); !ok || ctx.created != created+1 {
		t.Fatal("coming back did not build the program again")
	}
	if initFailures != 0 {
		t.Fatalf("counted %d failures while backgrounded, want none", initFailures)
	}
}
