package term

import "image/color"

// Attr is a bit set of character attributes.
type Attr uint8

const (
	AttrBold Attr = 1 << iota
	AttrDim
	AttrItalic
	AttrBlink
	AttrReverse
	AttrHidden
	AttrStrikethrough
)

// Style is the graphic rendition of a cell.
type Style struct {
	Fg        color.Color
	Bg        color.Color
	Attrs     Attr
	Underline int
}

func (s Style) isZero() bool {
	return s.Fg == nil && s.Bg == nil && s.Attrs == 0 && s.Underline == 0
}

// Link is an OSC 8 hyperlink attached to a cell.
type Link struct {
	URL string
}

// Cell is one terminal cell. A wide character occupies its own cell with
// Width 2 and leaves the next cell as a zero-width placeholder.
type Cell struct {
	Content string
	Width   int
	Style   Style
	Link    Link
	// Image is the id of an image whose top-left corner sits on this cell.
	// Placement is its placement id. ImageCols and ImageRows are its
	// placement size in cells. Other cells under the image are blank.
	Image     uint32
	Placement uint32
	ImageCols int
	ImageRows int
	ImageX    int
	ImageY    int
}

// EmptyCell is a blank cell with default style.
var EmptyCell = Cell{Content: " ", Width: 1}

// IsZero reports whether the cell carries no content and no style.
func (c Cell) IsZero() bool {
	return c.Content == "" && c.Width == 0 && c.Style.isZero() && c.Link.URL == "" && c.Image == 0 && c.Placement == 0
}

// IsBlank reports whether the cell is visually blank (space or empty) with
// default style.
func (c Cell) IsBlank() bool {
	return (c.Content == "" || c.Content == " ") && c.Style.isZero() && c.Link.URL == "" && c.Image == 0 && c.Placement == 0
}

func blankCell() Cell {
	return Cell{Content: " ", Width: 1}
}

// basic colors, close to the xterm defaults.
var basicColors = [256]color.RGBA{
	{0x00, 0x00, 0x00, 0xff}, {0xcd, 0x00, 0x00, 0xff},
	{0x00, 0xcd, 0x00, 0xff}, {0xcd, 0xcd, 0x00, 0xff},
	{0x00, 0x00, 0xee, 0xff}, {0xcd, 0x00, 0xcd, 0xff},
	{0x00, 0xcd, 0xcd, 0xff}, {0xe5, 0xe5, 0xe5, 0xff},
	{0x7f, 0x7f, 0x7f, 0xff}, {0xff, 0x00, 0x00, 0xff},
	{0x00, 0xff, 0x00, 0xff}, {0xff, 0xff, 0x00, 0xff},
	{0x5c, 0x5c, 0xff, 0xff}, {0xff, 0x00, 0xff, 0xff},
	{0x00, 0xff, 0xff, 0xff}, {0xff, 0xff, 0xff, 0xff},
}

func init() {
	// 16-231: 6x6x6 color cube.
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := 0; i < 216; i++ {
		r := levels[(i/36)%6]
		g := levels[(i/6)%6]
		b := levels[i%6]
		basicColors[16+i] = color.RGBA{r, g, b, 0xff}
	}
	// 232-255: grayscale ramp.
	for i := 0; i < 24; i++ {
		v := uint8(8 + i*10)
		basicColors[232+i] = color.RGBA{v, v, v, 0xff}
	}
}

// colorIndex returns one palette entry. Each terminal owns its palette so an
// OSC 4 update is local to the session that asked for it.
func (e *Emulator) colorIndex(n int) color.Color {
	if !e.paletteInit {
		e.palette = basicColors
		e.paletteInit = true
	}
	if n < 0 {
		n = 0
	}
	if n > 255 {
		n = 255
	}
	return e.palette[n]
}

func indexedColor(n int) color.Color {
	if n < 0 {
		n = 0
	}
	if n > 255 {
		n = 255
	}
	return basicColors[n]
}
