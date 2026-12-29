package gl

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
)

// fakeContext takes the calls that building a program and drawing a shape make.
type fakeContext struct {
	context

	linked      int // programs linked so far
	drawn       int
	staleErrors int // errors left over from earlier calls, until read
}

func (f *fakeContext) GetError() uint32 {
	if f.staleErrors > 0 {
		f.staleErrors--
		return 0x0502 // GL_INVALID_OPERATION
	}
	return 0
}
func (f *fakeContext) GetInteger(uint32) int                           { return 4096 }
func (f *fakeContext) CreateShader(uint32) Shader                      { return noShader }
func (f *fakeContext) ShaderSource(Shader, string)                     {}
func (f *fakeContext) CompileShader(Shader)                            {}
func (f *fakeContext) GetShaderInfoLog(Shader) string                  { return "" }
func (f *fakeContext) GetShaderi(Shader, uint32) int                   { return 1 }
func (f *fakeContext) CreateProgram() Program                          { return noProgram }
func (f *fakeContext) AttachShader(Program, Shader)                    {}
func (f *fakeContext) LinkProgram(Program)                             { f.linked++ }
func (f *fakeContext) GetProgramInfoLog(Program) string                { return "" }
func (f *fakeContext) GetProgrami(Program, uint32) int                 { return 1 }
func (f *fakeContext) UseProgram(Program)                              {}
func (f *fakeContext) CreateBuffer() Buffer                            { return noBuffer }
func (f *fakeContext) BindBuffer(uint32, Buffer)                       {}
func (f *fakeContext) BufferData(uint32, []float32, uint32)            {}
func (f *fakeContext) BufferSubData(uint32, []float32)                 {}
func (f *fakeContext) GetAttribLocation(Program, string) (a Attribute) { return a }
func (f *fakeContext) EnableVertexAttribArray(Attribute)               {}
func (f *fakeContext) GetUniformLocation(Program, string) (u Uniform)  { return u }
func (f *fakeContext) Uniform1f(Uniform, float32)                      {}
func (f *fakeContext) Uniform2f(Uniform, float32, float32)             {}
func (f *fakeContext) Uniform4f(Uniform, float32, float32, float32, float32) {
}
func (f *fakeContext) VertexAttribPointerWithOffset(Attribute, int, uint32, bool, int, int) {}
func (f *fakeContext) BlendFunc(uint32, uint32)                                             {}
func (f *fakeContext) DrawArrays(uint32, int, int)                                          { f.drawn++ }

func TestPainter_BuildsAProgramTheFirstTimeItDrawsWithIt(t *testing.T) {
	ctx := &fakeContext{}
	p := NewPainter(test.NewCanvas(), nil).(*painter)
	p.ctx = ctx
	p.programs = new(programSet)
	draw := func(o fyne.CanvasObject) {
		o.Resize(fyne.NewSize(10, 10))
		p.drawObject(o, fyne.NewPos(0, 0), fyne.NewSize(100, 100), nil)
	}

	draw(canvas.NewRectangle(color.Black))
	if ctx.linked != 1 {
		t.Fatalf("a rectangle built %d programs, want only its own", ctx.linked)
	}

	// Release builds never read GL errors, so drawing can leave some behind.
	ctx.staleErrors = 3
	draw(canvas.NewCircle(color.Black))
	draw(canvas.NewRectangle(color.Black))
	draw(canvas.NewCircle(color.Black))
	if ctx.linked != 2 {
		t.Fatalf("two kinds of shape built %d programs, want one each", ctx.linked)
	}
	if ctx.drawn != 4 {
		t.Fatalf("drew %d shapes, want all 4", ctx.drawn)
	}
}

func TestProgramSpecs_NameAShader(t *testing.T) {
	for id, spec := range programSpecs {
		vert, frag := shaderSourceNamed(spec.shader + shaderSuffix)
		if vert == nil || frag == nil || spec.bufSize == 0 {
			t.Errorf("program %d has no shader or no buffer: %+v", id, spec)
		}
	}
}
