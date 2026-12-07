package main

import (
	"github.com/wuhen8/fletra/internal/hostimport"
	"github.com/wuhen8/fletra/internal/sshconfig"
	"github.com/wuhen8/fletra/internal/textenc"
)

// Bind the application localizer into leaf packages that cannot import the
// root package. Done in init so every caller gets the selected language.
func init() {
	sshconfig.SetTranslator(func(source string) string { return L(source) })
	textenc.SetTranslator(func(source string) string { return L(source) })
	hostimport.SetTranslator(func(source string) string { return L(source) })
}
