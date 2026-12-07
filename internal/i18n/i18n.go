package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode"
)

// Supported interface languages. zh-CN is the source language and needs no
// dictionary; every other locale is an embedded JSON map from the Chinese
// source string to its translation.
const (
	LanguageChinese = "zh-CN"
	LanguageEnglish = "en-US"
)

type languageOption struct {
	Code  string
	Label string
}

var supportedLanguages = []languageOption{
	{Code: LanguageChinese, Label: "简体中文"},
	{Code: LanguageEnglish, Label: "English"},
}

type LanguageOption = languageOption

var SupportedLanguages = supportedLanguages

func NormalizeLanguage(code string) string { return normalizeLanguage(code) }

func LanguageLabel(code string) string { return languageLabel(code) }

func LanguageCode(label string) string { return languageCode(label) }

//go:embed en-US.json
var localeFiles embed.FS

var currentLanguage atomic.Value

var localeMessages = map[string]map[string]string{
	LanguageChinese: {},
}

func init() {
	currentLanguage.Store(LanguageChinese)
	data, err := localeFiles.ReadFile("en-US.json")
	if err != nil {
		panic("read language bundle: " + err.Error())
	}
	var messages map[string]string
	if err := json.Unmarshal(data, &messages); err != nil {
		panic("parse language bundle: " + err.Error())
	}
	localeMessages[LanguageEnglish] = messages
}

// normalizeLanguage maps common language tags to one of the interfaces the
// app ships. Unknown values fall back to Simplified Chinese.
func normalizeLanguage(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	switch {
	case code == "" || strings.HasPrefix(code, "zh"):
		return LanguageChinese
	case strings.HasPrefix(code, "en"):
		return LanguageEnglish
	default:
		return LanguageChinese
	}
}

func languageLabel(code string) string {
	code = normalizeLanguage(code)
	for _, item := range supportedLanguages {
		if item.Code == code {
			return item.Label
		}
	}
	return supportedLanguages[0].Label
}

func languageCode(label string) string {
	label = strings.TrimSpace(label)
	for _, item := range supportedLanguages {
		if label == item.Label || label == item.Code {
			return item.Code
		}
	}
	return LanguageChinese
}

func currentLocale() string {
	if v, ok := currentLanguage.Load().(string); ok {
		return normalizeLanguage(v)
	}
	return LanguageChinese
}

// SetLanguage switches the interface language immediately. It only affects
// strings translated after this call; the next frame is rendered in the new
// language.
func SetLanguage(code string) {
	currentLanguage.Store(normalizeLanguage(code))
}

func isEnglish() bool {
	return currentLocale() == LanguageEnglish
}

// L translates a source UI string. When format arguments are supplied, it
// formats the translated string with fmt.Sprintf, which lets callers keep the
// existing formatting style while preserving placeholder order.
func L(source string, args ...any) string {
	message := source
	if isEnglish() {
		if translated, ok := localeMessages[LanguageEnglish][source]; ok {
			message = translated
		}
	}
	if len(args) > 0 {
		// %w is only meaningful to fmt.Errorf. Returning the localized format
		// string lets the caller keep the error chain instead of flattening it.
		if strings.Contains(message, "%w") {
			return message
		}
		return fmt.Sprintf(message, args...)
	}
	return message
}

// labelIs compares a UI label against its source text in either language.
func labelIs(label, source string) bool {
	return label == source || label == L(source)
}

func CurrentLocale() string { return currentLocale() }

func HasHan(s string) bool { return hasHan(s) }

func LookupEnglish(source string) (string, bool) {
	v, ok := localeMessages[LanguageEnglish][source]
	return v, ok
}

func LabelIs(label, source string) bool { return labelIs(label, source) }

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
