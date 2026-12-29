//go:build no_text_template

package lang

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReplaceFields_Unsupported(t *testing.T) {
	data := map[string]any{"Name": "Ada"}
	for _, text := range []string{
		"{{if .Name}}x{{end}}", "{{.Name | len}}", "{{.Name.First}}", "{{Name}}", "{{.Name", "{{`x`}}", "{{len .Name}}", "{{/* .Name */}}",
	} {
		assert.Equal(t, text, replaceFields(text, "", "", data))
	}
	assert.Equal(t, "{{.Age}}", replaceFields("{{.Age}}", "", "", struct{ Name string }{"Ada"}))
	assert.Equal(t, "{{.Name}}", replaceFields("{{.Name}}", "", "", nil))
}

// The toolkit's translations are parsed when they are needed.
func BenchmarkAddBuiltIn(b *testing.B) {
	orig := translated
	defer func() { translated = orig }()
	b.ReportAllocs()
	for b.Loop() {
		translated = translated[:1:1]
		if err := addBuiltIn(); err != nil {
			b.Fatal(err)
		}
	}
}
