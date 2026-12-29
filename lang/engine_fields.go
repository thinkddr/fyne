//go:build no_text_template

package lang

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"

	"fyne.io/fyne/v2"
)

// messages are the translations of one language, by ID.
type messages map[string]*i18n.Message

// fieldLocalizer looks messages up like i18n.Localizer, without its templates.
type fieldLocalizer struct {
	tag language.Tag
}

var (
	localizer *fieldLocalizer

	// added are the translations of the application.
	added = map[language.Tag]messages{}
	// builtIn are those of the toolkit. An application uses one or two of the languages, so
	// each is parsed the first time that a message is looked up in it.
	builtIn = map[language.Tag]func() messages{}
)

func addBuiltIn() error {
	files, err := translations.ReadDir("translations")
	if err != nil {
		return err
	}
	for _, f := range files {
		name := f.Name()
		// Without data it only reads the language from the name.
		file, err := i18n.ParseMessageFileBytes(nil, name, nil)
		if err != nil {
			return err
		}
		builtIn[file.Tag] = sync.OnceValue(func() messages {
			data, err := translations.ReadFile("translations/" + name)
			if err == nil {
				file, err = i18n.ParseMessageFileBytes(data, name, nil)
			}
			if err != nil {
				fyne.LogError("Error occurred loading built-in translations", err)
				return nil
			}
			return byID(nil, file.Messages)
		})
		translated = append(translated, file.Tag)
	}
	updateLocalizer()
	return nil
}

func addMessages(data []byte, name string) (language.Tag, error) {
	f, err := i18n.ParseMessageFileBytes(data, name, map[string]i18n.UnmarshalFunc{"json": json.Unmarshal})
	if err != nil {
		return language.Und, err
	}
	added[f.Tag] = byID(added[f.Tag], f.Messages)
	return f.Tag, nil
}

func byID(to messages, list []*i18n.Message) messages {
	if to == nil {
		to = make(messages, len(list))
	}
	for _, m := range list {
		to[m.ID] = m
	}
	return to
}

// find returns the message of a language, or nil.
func find(tag language.Tag, key string) *i18n.Message {
	if m := added[tag][key]; m != nil {
		return m
	}
	if load := builtIn[tag]; load != nil {
		return load()[key]
	}
	return nil
}

// localize looks up a message, in the plural form of count unless it is nil. It looks in the
// language, then in the default one, and then takes the fallback.
func localize(key, fallback string, count *int, data []any) string {
	var fields any
	if len(data) > 0 {
		fields = data[0]
	} else if count != nil {
		fields = map[string]any{"PluralCount": *count}
	}

	for _, tag := range []language.Tag{localizer.tag, translated[0]} {
		if m := find(tag, key); m != nil {
			if text := pluralForm(tag, m, count); text != "" {
				return replaceFields(text, m.LeftDelim, m.RightDelim, fields)
			}
		}
	}
	return replaceFields(fallback, "", "", fields)
}

// pluralForm is the text of m for count things, or the one for other if it has no such form.
func pluralForm(tag language.Tag, m *i18n.Message, count *int) string {
	text := ""
	if count != nil {
		n := *count
		if n < 0 {
			n = -n
		}
		switch plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0) {
		case plural.Zero:
			text = m.Zero
		case plural.One:
			text = m.One
		case plural.Two:
			text = m.Two
		case plural.Few:
			text = m.Few
		case plural.Many:
			text = m.Many
		}
	}
	if text == "" {
		text = m.Other
	}
	return text
}

var errUnsupported = errors.New("only fields such as {{.Name}} work with the build tag no_text_template")

// replaceFields replaces each {{.Name}} of text with that field or key of data. A text with
// anything else between the delimiters is returned as it is.
func replaceFields(text, left, right string, data any) string {
	if left == "" {
		left = "{{"
	}
	if right == "" {
		right = "}}"
	}
	if !strings.Contains(text, left) {
		return text
	}

	out := &strings.Builder{}
	for rest := text; ; {
		before, action, found := strings.Cut(rest, left)
		out.WriteString(before)
		if !found {
			return out.String()
		}
		var closed bool
		action, rest, closed = strings.Cut(action, right)
		name, isField := strings.CutPrefix(strings.TrimSpace(action), ".")
		value, err := field(data, name)
		if !closed || !isField {
			err = errUnsupported
		}
		if err != nil {
			fyne.LogError("Translation failure in "+text, err)
			return text
		}
		fmt.Fprint(out, value)
	}
}

// field returns an exported field of a struct or a key of a map.
func field(data any, name string) (any, error) {
	if strings.ContainsFunc(name, func(r rune) bool { return strings.ContainsRune(" .|()\"`", r) }) {
		return nil, errUnsupported
	}
	v := reflect.ValueOf(data)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	switch {
	case name == "" && v.IsValid():
		return v.Interface(), nil
	case v.Kind() == reflect.Struct:
		if f := v.FieldByName(name); f.IsValid() && f.CanInterface() {
			return f.Interface(), nil
		}
	case v.Kind() == reflect.Map && v.Type().Key().Kind() == reflect.String:
		if f := v.MapIndex(reflect.ValueOf(name).Convert(v.Type().Key())); f.IsValid() {
			return f.Interface(), nil
		}
		return "<no value>", nil // as text/template does
	}
	return nil, fmt.Errorf("no field %q in %T", name, data)
}

// A utility for setting up languages - available to unit tests for overriding system
func setupLang(lang string) {
	_, i, _ := language.NewMatcher(translated).Match(language.Make(lang))
	localizer = &fieldLocalizer{tag: translated[i]}
}
