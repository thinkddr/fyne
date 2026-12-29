package lang

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
)

// These tests run with and without the build tag no_text_template: both engines have to
// give the same text.

var readyAtStart bool

func TestMain(m *testing.M) {
	readyAtStart = localizer != nil
	os.Exit(m.Run())
}

// An application that adds no translations still uses those of the toolkit.
func TestReadyWithoutTranslationsOfTheApplication(t *testing.T) {
	assert.True(t, readyAtStart)
}

func TestLocalize_Fields(t *testing.T) {
	require.NoError(t, AddTranslations(fyne.NewStaticResource("en.json", []byte(`{
		"engine.greeting": "Hello {{.Name}}",
		"engine.delims": {"other": "Hello <<.Name>> {{x}}", "leftDelim": "<<", "rightDelim": ">>"},
		"engine.nested": {"deep": "Down here"}
	}`))))
	setupLang("en")

	type person struct{ Name string }
	named := map[string]any{"Name": "Ada", "Age": 36}

	assert.Equal(t, "Hello Ada", X("engine.greeting", "FAIL", person{"Ada"}))
	assert.Equal(t, "Hello Ada", X("engine.greeting", "FAIL", &person{"Ada"}))
	assert.Equal(t, "Hello Ada", X("engine.greeting", "FAIL", named))
	assert.Equal(t, "Hello <no value>", X("engine.greeting", "FAIL", map[string]any{}))
	assert.Equal(t, "Hello Ada {{x}}", X("engine.delims", "FAIL", named))
	assert.Equal(t, "Down here", X("engine.nested.deep", "FAIL"))

	assert.Equal(t, "Ada is 36 years, Ada", L("{{ .Name }} is {{.Age}} years, {{.Name}}", named))
	assert.Equal(t, "One: thing", L("One: {{.}}", "thing"))
	assert.Equal(t, "{ .Name }", L("{ .Name }", named))
}

func TestLocalizePlural_Forms(t *testing.T) {
	require.NoError(t, AddTranslations(fyne.NewStaticResource("pl.json", []byte(`{
		"engine.files": {
			"one": "{{.PluralCount}} plik",
			"few": "{{.PluralCount}} pliki",
			"many": "{{.PluralCount}} plików",
			"other": "{{.PluralCount}} pliku"
		}
	}`))))
	setupLang("pl")
	defer setupLang("en")

	for count, want := range map[int]string{
		0: "0 plików", 1: "1 plik", 3: "3 pliki", 5: "5 plików", 12: "12 plików", 22: "22 pliki", 25: "25 plików",
	} {
		assert.Equal(t, want, XN("engine.files", "FAIL", count))
	}
	assert.Equal(t, "Tuck", XN("engine.files.missing", "Tuck", 3))
}

func TestBuiltInTranslations_AllLanguages(t *testing.T) {
	defer setupLang("en")
	files, err := translations.ReadDir("translations")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, f := range files {
		data, err := translations.ReadFile("translations/" + f.Name())
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(data, &raw))

		name := f.Name()[len("base.") : len(f.Name())-len(".json")]
		setupLang(name)
		for key, value := range raw {
			if forms, ok := value.(map[string]any); ok {
				value = forms["other"]
			}
			assert.Equal(t, value, X(key, "FAIL"), "%s in %s", key, name)
		}
	}
}

// An application adds to the toolkit's translations and can replace them.
func TestAddTranslations_OverBuiltIn(t *testing.T) {
	require.NoError(t, AddTranslations(fyne.NewStaticResource("sv.json", []byte(`{"Cancel": "Nej tack"}`))))
	setupLang("sv")
	defer func() {
		assert.NoError(t, AddTranslations(fyne.NewStaticResource("sv.json", []byte(`{"Cancel": "Avbryt"}`))))
		setupLang("en")
	}()
	assert.Equal(t, "Nej tack", L("Cancel"))
	assert.Equal(t, "Avsluta", L("Quit"))
}
