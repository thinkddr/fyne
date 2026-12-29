//go:build !no_text_template

package lang

import (
	"encoding/json"
	"log"
	"strings"
	"text/template"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"

	"fyne.io/fyne/v2"
)

var (
	bundle    = newBundle()
	localizer *i18n.Localizer
)

func newBundle() *i18n.Bundle {
	b := i18n.NewBundle(language.English)
	b.RegisterUnmarshalFunc("json", json.Unmarshal)
	return b
}

func addBuiltIn() error { return AddTranslationsFS(translations, "translations") }

func addMessages(data []byte, name string) (language.Tag, error) {
	f, err := bundle.ParseMessageFileBytes(data, name)
	if err != nil {
		return language.Und, err
	}
	return f.Tag, nil
}

// localize looks up a message, in the plural form of count unless it is nil.
func localize(key, fallback string, count *int, data []any) string {
	conf := &i18n.LocalizeConfig{
		DefaultMessage: &i18n.Message{
			ID:    key,
			Other: fallback,
		},
	}
	if count != nil {
		conf.PluralCount = *count
	}
	if len(data) > 0 {
		conf.TemplateData = data[0]
	}

	ret, err := localizer.Localize(conf)
	if err != nil {
		fyne.LogError("Translation failure", err)

		// ret can still have a fallback string even if err is set
		if ret == "" {
			return fallbackWithData(key, fallback, conf.TemplateData)
		}
	}
	return ret
}

func fallbackWithData(key, fallback string, data any) string {
	t, err := template.New(key).Parse(fallback)
	if err != nil {
		log.Println("Could not parse fallback template")
		return fallback
	}
	str := &strings.Builder{}
	_ = t.Execute(str, data)
	return str.String()
}

// A utility for setting up languages - available to unit tests for overriding system
func setupLang(lang string) {
	localizer = i18n.NewLocalizer(bundle, lang)
}
