// Package lang introduces a translation and localisation API for Fyne applications.
//
// Translation bundles are JSON files in the format used by
// github.com/nicksnyder/go-i18n. The simplest form maps each key to its
// translation directly:
//
//	{
//	    "Open":   "Ouvrir",
//	    "Cancel": "Annuler"
//	}
//
// For plurals or richer messages a value can be an object that uses the
// reserved keys "id", "description", "hash", "leftdelim", "rightdelim",
// "zero", "one", "two", "few", "many", "other" and "translation" (matched
// case-insensitively).
//
// Those reserved words cannot appear as top-level keys in a translation file
// when other top-level keys are also present — the loader will reject the file
// with an error such as:
//
//	reserved keys [Description] mixed with unreserved keys [Name Type]
//
// If you need to translate one of those words on its own, either pass a more
// contextual fallback to Localize (lang.L) — for example "Item description"
// instead of just "Description" — so the derived key avoids the reserved word,
// or use LocalizeKey (lang.X) with an explicit key, for example
// lang.X("label.description", "Description").
//
// With the build tag no_text_template the messages can only contain fields, as in
// "Hello {{.Name}}", and not the rest of the text/template syntax. That package calls methods
// by name, so linking it keeps every exported method of the application in the binary:
// without it applications are about 10% smaller.
//
// Since 2.5
package lang

import (
	"embed"
	"sync"
	"sync/atomic"

	"github.com/jeandeaual/go-locale"

	"fyne.io/fyne/v2"

	"golang.org/x/text/language"
)

const fallbackLang = "en"

var (
	// L is a shortcut to localize a string, similar to the gettext "_" function.
	// More info available on the `Localize` function.
	L = Localize

	// N is a shortcut to localize a string with plural forms, similar to the ngettext function.
	// More info available on the `LocalizePlural` function.
	N = LocalizePlural

	// X is a shortcut to get the localization of a string with specified key, similar to pgettext.
	// More info available on the `LocalizeKey` function.
	X = LocalizeKey

	// XN is a shortcut to get the localization plural form of a string with specified key, similar to npgettext.
	// More info available on the `LocalizePluralKey` function.
	XN = LocalizePluralKey

	setupOnce sync.Once
	retryOnce sync.Once

	// localePending defers the initial lookup until the runtime is ready.
	localePending atomic.Bool

	//go:embed translations
	translations embed.FS
	translated   []language.Tag
)

// Localize asks the translation engine to translate a string, this behaves like the gettext "_" function.
// The string can be templated and the template data can be passed as a struct with exported fields,
// or as a map of string keys to any suitable value.
func Localize(in string, data ...any) string {
	return LocalizeKey(in, in, data...)
}

// LocalizeKey asks the translation engine for the translation with specific ID.
// If it cannot be found then the fallback will be used.
// The string can be templated and the template data can be passed as a struct with exported fields,
// or as a map of string keys to any suitable value.
func LocalizeKey(key, fallback string, data ...any) string {
	ensureLocalizer()
	return localize(key, fallback, nil, data)
}

// LocalizePlural asks the translation engine to translate a string from one of a number of plural forms.
// This behaves like the ngettext function, with the `count` parameter determining the plurality looked up.
// The string can be templated and the template data can be passed as a struct with exported fields,
// or as a map of string keys to any suitable value.
func LocalizePlural(in string, count int, data ...any) string {
	return LocalizePluralKey(in, in, count, data...)
}

// LocalizePluralKey asks the translation engine for the translation with specific ID in plural form.
// This behaves like the npgettext function, with the `count` parameter determining the plurality looked up.
// If it cannot be found then the fallback will be used.
// The string can be templated and the template data can be passed as a struct with exported fields,
// or as a map of string keys to any suitable value.
func LocalizePluralKey(key, fallback string, count int, data ...any) string {
	ensureLocalizer()
	return localize(key, fallback, &count, data)
}

// AddTranslations allows an app to load a bundle of translations.
// The language that this relates to will be inferred from the resource name, for example "fr.json".
// The data should be in json format following the structure described in the
// package documentation.
func AddTranslations(r fyne.Resource) error {
	defer updateLocalizer()
	return addLanguage(r.Content(), r.Name())
}

// AddTranslationsForLocale allows an app to load a bundle of translations for a specified locale.
// The data should be in json format.
func AddTranslationsForLocale(data []byte, l fyne.Locale) error {
	defer updateLocalizer()
	return addLanguage(data, l.String()+".json")
}

// AddTranslationsFS supports adding all translations in one calling using an `embed.FS` setup.
// The `dir` parameter specifies the name or path of the directory containing translation files
// inside this embedded filesystem.
// Each file should be a json file with the name following pattern [prefix.]lang.json.
// See the package documentation for the expected file structure.
func AddTranslationsFS(fs embed.FS, dir string) (retErr error) {
	files, err := fs.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, f := range files {
		name := f.Name()
		data, err := fs.ReadFile(dir + "/" + name)
		if err != nil {
			if retErr == nil {
				retErr = err
			}
			continue
		}

		err = addLanguage(data, name)
		if err != nil {
			if retErr == nil {
				retErr = err
			}
			continue
		}
	}

	updateLocalizer()

	return retErr
}

func addLanguage(data []byte, name string) error {
	tag, err := addMessages(data, name)
	if err != nil {
		return err
	}

	translated = append(translated, tag)
	return nil
}

func init() {
	translated = []language.Tag{language.Make(fallbackLang)} // the first item in this list will be the fallback if none match
	if err := addBuiltIn(); err != nil {
		fyne.LogError("Error occurred loading built-in translations", err)
	}
}

// updateLocalizer Finds the closest translation from the user's locale list and sets it up
func updateLocalizer() {
	setupOnce.Do(initRuntime)

	if !runtimeReady() {
		// Android package init runs before the JVM context is registered.
		localePending.Store(true)
		setupLang(fallbackLang)
		return
	}

	all, err := locale.GetLocales()
	if err != nil {
		fyne.LogError("Failed to load user locales", err)
		all = []string{fallbackLang}
	}
	setupLang(closestSupportedLocale(all).LanguageString())
	localePending.Store(false)
}

// ensureLocalizer retries a locale lookup that was skipped during init.
func ensureLocalizer() {
	if localePending.Load() && runtimeReady() {
		retryOnce.Do(updateLocalizer)
	}
}
