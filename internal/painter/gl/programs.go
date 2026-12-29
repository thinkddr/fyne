package gl

// programID names one of the programs that draw Fyne's own shapes.
type programID int

const (
	programSimple programID = iota // textures: text, images, rasters and gradients
	programBlur
	programLine
	programRectangle
	programRoundRectangle
	programPolygon
	programArc
	programBezierCurve
	programArbitraryPolygon
	programEllipse

	programCount
)

// programSpecs has the shader each program is built from, without the suffix of the
// embedded systems versions, and how many floats the vertices of one shape take.
var programSpecs = [programCount]struct {
	shader  string
	bufSize int
}{
	programSimple:           {"simple", 20},
	programBlur:             {"blur", 20},
	programLine:             {"line", 24},
	programRectangle:        {"rectangle", 16},
	programRoundRectangle:   {"round_rectangle", 16},
	programPolygon:          {"polygon", 16},
	programArc:              {"arc", 16},
	programBezierCurve:      {"bezier_curve", 16},
	programArbitraryPolygon: {"arbitrary_polygon", 16},
	programEllipse:          {"ellipse", 16},
}

// programSet holds the programs built so far on one GL context.
type programSet [programCount]programState

// useProgram makes a program the current one, building it the first time something is
// drawn with it. Most apps draw with four of the ten, and each one that is built costs
// time at startup and about 1.5MB of driver memory for as long as the context lives.
//
// It reports false when the program could not be built this time, which only happens on
// mobile (see programFailed). The caller has nothing to draw with then.
func (p *painter) useProgram(id programID) (programState, bool) {
	state := &p.programs[id]
	if state.uniforms == nil {
		built, err := p.buildProgram(id)
		if err != nil {
			p.programFailed(err)
			return programState{}, false
		}
		if !p.programBuilt() {
			return programState{}, false
		}
		*state = built
	}
	p.ctx.UseProgram(state.ref)
	return *state, true
}

func (p *painter) buildProgram(id programID) (programState, error) {
	spec := programSpecs[id]
	vertexSrc, fragmentSrc := shaderSourceNamed(spec.shader + shaderSuffix)
	if vertexSrc == nil {
		panic("shader not found: " + spec.shader + shaderSuffix)
	}
	ref, err := p.createProgramFromSource(vertexSrc, fragmentSrc)
	if err != nil {
		return programState{}, err
	}
	return p.newProgramState(ref, spec.bufSize), nil
}

func (p *painter) newProgramState(ref Program, bufSize int) programState {
	return programState{
		ref:        ref,
		buff:       p.createBuffer(bufSize),
		uniforms:   make(map[string]*uniformState),
		attributes: make(map[string]Attribute),
	}
}

// clearGLErrors reads the error flags GL keeps until they are read. The loop is bounded:
// a lost context can report an error forever.
func clearGLErrors(ctx context) {
	for range 8 {
		if ctx.GetError() == 0 {
			return
		}
	}
}
