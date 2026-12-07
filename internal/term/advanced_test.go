package term

import (
	"bytes"
	"image/color"
	"testing"
)

func TestImagePlacementFollowsLineAndReflow(t *testing.T) {
	e := NewEmulator(20, 6)
	e.SetCellPixels(8, 16)
	e.WriteString("\x1b[2;6H")
	e.WriteString("\x1b_Gf=100,a=T,i=9,c=2,r=2;" + pngBase64(t) + "\x1b\\")
	ps := e.Placements()
	if len(ps) != 1 || ps[0].Column != 5 || ps[0].WidthCells != 2 || ps[0].HeightCells != 2 {
		t.Fatalf("placement = %+v", ps)
	}
	lineID := ps[0].LineID
	if row, ok := e.ImageRow(lineID); !ok || row != 1 {
		t.Fatalf("row = %d, %v", row, ok)
	}
	for i := 0; i < 5; i++ {
		e.WriteString("\r\n")
	}
	if _, ok := e.ImageRow(lineID); !ok {
		t.Fatal("image line vanished after scrolling")
	}
	e.Resize(10, 6)
	if _, ok := e.ImageRow(lineID); !ok {
		t.Fatal("image line vanished after reflow")
	}
}

func TestKittyPlacementCropDeleteAndOrder(t *testing.T) {
	e := NewEmulator(20, 6)
	data := pngBase64(t)
	e.WriteString("\x1b_Gf=100,a=t,i=5;" + data + "\x1b\\")
	e.WriteString("\x1b_Ga=p,i=5,p=9,c=2,r=2,X=1,Y=1,w=2,h=2,z=7;\x1b\\")
	e.WriteString("\x1b_Gf=100,a=T,i=6,p=3,c=1,r=1,z=1;" + data + "\x1b\\")
	ps := e.Placements()
	if len(ps) != 2 {
		t.Fatalf("placements = %+v", ps)
	}
	if ps[0].Z != 1 || ps[1].Z != 7 || ps[1].ProtocolPlacement != 9 || ps[1].Source.Min.X != 1 {
		t.Fatalf("placement order/crop = %+v", ps)
	}
	e.WriteString("\x1b_Ga=d,d=p,p=9;\x1b\\")
	if got := len(e.Placements()); got != 1 {
		t.Fatalf("placement delete left %d", got)
	}
	e.WriteString("\x1b_Ga=d,d=I,i=6;\x1b\\")
	if got := len(e.Placements()); got != 0 {
		t.Fatalf("image delete left %d", got)
	}
}

func TestItermPercentAndAspect(t *testing.T) {
	e := NewEmulator(40, 10)
	e.SetCellPixels(10, 20)
	e.WriteString("\x1b]1337;File=inline=1;width=50%;preserveAspectRatio=1:" + pngBase64(t) + "\x07")
	img := e.Image(1)
	if img == nil || img.Cols != 20 || img.Rows < 1 {
		t.Fatalf("iterm percent image = %+v", img)
	}
}

func TestSixelHLS(t *testing.T) {
	e := NewEmulator(20, 6)
	e.WriteString("\x1bPq\"1;1;2;6#1;1;0;50;100#1~~\x1b\\")
	img := e.Image(1)
	if img == nil || img.Source == nil {
		t.Fatal("missing sixel image")
	}
	r, g, b, _ := img.Source.At(0, 0).RGBA()
	if r < 0x8000 || g > 0x1000 || b > 0x1000 {
		t.Fatalf("HLS red = %#x %#x %#x", r, g, b)
	}
}

func TestScreenDiffOnlyWritesChangedRows(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("one\r\ntwo")
	prev := e.SnapshotActive()
	e.WriteString("\x1b[2;2HX")
	diff := e.ScreenDiff(prev)
	if !bytes.Contains(diff, []byte("X")) {
		t.Fatalf("diff missing change: %q", diff)
	}
	if bytes.Contains(diff, []byte("one")) {
		t.Fatalf("diff repainted unchanged row: %q", diff)
	}
	e.WriteString("\x1b[?25l\x1b[2 q")
	diff = e.ScreenDiff(e.SnapshotActive())
	if !bytes.Contains(diff, []byte("\x1b[?25l")) {
		t.Fatalf("diff missing hidden cursor: %q", diff)
	}
}

func TestSixelPaletteColor(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("\x1bPq#2;2;100;0;0#2~~\x1b\\")
	img := e.Image(1)
	if img == nil {
		t.Fatal("missing image")
	}
	c := img.Source.At(0, 0).(color.NRGBA)
	if c.R < 200 || c.G > 20 || c.B > 20 {
		t.Fatalf("palette color = %+v", c)
	}
}
