package main

import "github.com/wuhen8/fletra/internal/i18n"

// Compatibility shims while the root package is being split. UI code keeps
// its existing L/normalizeLanguage call sites; new packages import
// internal/i18n directly.

const (
	LanguageChinese = i18n.LanguageChinese
	LanguageEnglish = i18n.LanguageEnglish
)

type languageOption = i18n.LanguageOption

var supportedLanguages = i18n.SupportedLanguages

func normalizeLanguage(code string) string { return i18n.NormalizeLanguage(code) }

func languageLabel(code string) string { return i18n.LanguageLabel(code) }

func languageCode(label string) string { return i18n.LanguageCode(label) }

func currentLocale() string { return i18n.CurrentLocale() }

func hasHan(s string) bool { return i18n.HasHan(s) }

func englishTranslation(source string) (string, bool) { return i18n.LookupEnglish(source) }

func labelIs(label, source string) bool { return i18n.LabelIs(label, source) }

func SetLanguage(code string) { i18n.SetLanguage(code) }

func L(source string, args ...any) string { return i18n.L(source, args...) }
