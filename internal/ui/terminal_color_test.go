package ui

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/wuhen8/fletra/internal/term"
)

func TestTerminalReverseVideoDefaults(t *testing.T) {
	fg := s.RGB(216, 225, 234)
	bg := s.RGB(9, 12, 17)
	text, background := termCellColors(term.Style{Attrs: term.AttrReverse}, fg, bg)
	if text != bg || background != fg {
		t.Fatalf("reverse defaults = text %v, bg %v; want %v/%v", text, background, bg, fg)
	}
}

func TestTerminalReverseVideoExplicitColors(t *testing.T) {
	red := color.RGBA{R: 220, G: 50, B: 50, A: 255}
	blue := color.RGBA{R: 40, G: 80, B: 220, A: 255}
	text, background := termCellColors(term.Style{Fg: red, Bg: blue, Attrs: term.AttrReverse}, s.RGB(0, 0, 0), s.RGB(255, 255, 255))
	if text != s.RGB(40, 80, 220) || background != s.RGB(220, 50, 50) {
		t.Fatalf("reverse colors = text %v, bg %v", text, background)
	}
}
