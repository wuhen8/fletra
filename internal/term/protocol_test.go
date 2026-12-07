package term

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func takeReplies(t *testing.T, e *Emulator) string {
	t.Helper()
	e.replyMu.Lock()
	defer e.replyMu.Unlock()
	out := string(e.replies)
	e.replies = nil
	return out
}

func pngBase64(t *testing.T) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 40, B: 20, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestDeviceAttributesAndVersion(t *testing.T) {
	e := NewEmulator(20, 5)
	e.WriteString("\x1b[c")
	if got := takeReplies(t, e); got != "\x1b[?62;22c" {
		t.Fatalf("DA1 = %q", got)
	}
	e.WriteString("\x1b[>c")
	if got := takeReplies(t, e); got != "\x1b[>1;10;0c" {
		t.Fatalf("DA2 = %q", got)
	}
	e.WriteString("\x1b[>q")
	if got := takeReplies(t, e); !strings.HasPrefix(got, "\x1bP>|Fletra") {
		t.Fatalf("XTVERSION = %q", got)
	}
}

func TestRepeatAndTabs(t *testing.T) {
	e := NewEmulator(40, 5)
	e.WriteString("A\x1b[3b")
	if got := strings.TrimSpace(e.String()); got != "AAAA" {
		t.Fatalf("REP = %q", got)
	}
	e.WriteString("\x1b[5G\x1bH\r\t")
	if pos := e.CursorPosition(); pos.X != 4 {
		t.Fatalf("custom tab x = %d", pos.X)
	}
	e.WriteString("\x1b[g\r\x1b[I")
	if pos := e.CursorPosition(); pos.X != 8 {
		t.Fatalf("cleared tab x = %d", pos.X)
	}
}

func TestCharsetAndAlignment(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("\x1b(0q\x1b(Bq")
	line := e.main.lines[0]
	if line[0].Content != "─" || line[1].Content != "q" {
		t.Fatalf("charset cells = %q %q", line[0].Content, line[1].Content)
	}
	e.WriteString("\x1b#8")
	for x := 0; x < 10; x++ {
		if e.main.lines[0][x].Content != "E" {
			t.Fatalf("DECALN cell %d = %q", x, e.main.lines[0][x].Content)
		}
	}
}

func TestModesStyleAndKitty(t *testing.T) {
	e := NewEmulator(20, 5)
	e.WriteString("\x1b[?5h")
	if !e.ReverseVideo() {
		t.Fatal("DECSCNM not set")
	}
	e.WriteString("\x1b[3 q")
	if e.CursorStyle() != 3 {
		t.Fatalf("DECSCUSR = %d", e.CursorStyle())
	}
	e.WriteString("\x1b[=5u")
	if e.KittyFlags() != 5 {
		t.Fatalf("kitty flags = %d", e.KittyFlags())
	}
	e.WriteString("\x1b[>u")
	e.WriteString("\x1b[=2u")
	e.WriteString("\x1b[<u")
	if e.KittyFlags() != 5 {
		t.Fatalf("kitty pop = %d", e.KittyFlags())
	}
	e.WriteString("\x1b[?u")
	if got := takeReplies(t, e); got != "\x1b[?5u" {
		t.Fatalf("kitty query = %q", got)
	}
}

func TestWindowPixelReport(t *testing.T) {
	e := NewEmulator(80, 24)
	e.SetCellPixels(9, 17)
	e.WriteString("\x1b[18t")
	if got := takeReplies(t, e); got != "\x1b[8;24;80t" {
		t.Fatalf("18t = %q", got)
	}
	e.WriteString("\x1b[14t")
	if got := takeReplies(t, e); got != "\x1b[4;408;720t" {
		t.Fatalf("14t = %q", got)
	}
}

func TestKittyAndITermImages(t *testing.T) {
	e := NewEmulator(40, 10)
	data := pngBase64(t)
	e.WriteString("\x1b_Gf=100,a=T,i=7,c=3,r=2;" + data + "\x1b\\")
	img := e.Image(7)
	if img == nil || img.Cols != 3 || img.Rows != 2 || img.Width != 4 {
		t.Fatalf("kitty image = %+v", img)
	}
	if c := e.main.lines[0][0]; c.Image != 7 || c.ImageCols != 3 || c.ImageRows != 2 {
		t.Fatalf("kitty anchor = %+v", c)
	}
	e.WriteString("\x1b]1337;File=inline=1;width=2;height=3:" + data + "\x07")
	img = e.Image(1)
	if img == nil || img.Cols != 2 || img.Rows != 3 {
		t.Fatalf("iterm image = %+v", img)
	}
}

func TestSixelImage(t *testing.T) {
	e := NewEmulator(40, 10)
	e.WriteString("\x1bPq\"1;1;3;6#0;2;100;0;0#0~~\x1b\\")
	img := e.Image(1)
	if img == nil || img.Width != 3 || img.Height != 6 {
		t.Fatalf("sixel image = %+v", img)
	}
}

func TestSixelLargeImageDecodesOffThread(t *testing.T) {
	e := NewEmulator(40, 10)
	payload := "\x1bPq\"1;1;200;1200#0;2;100;0;0" + strings.Repeat("!200~-", 200) + "\x1b\\"
	e.WriteString(payload)
	img := e.Image(1)
	if img == nil || !img.Pending || img.Source != nil {
		t.Fatalf("large sixel should be pending: %+v", img)
	}
	for i := 0; i < 100 && e.PendingImages(); i++ {
		time.Sleep(5 * time.Millisecond)
		e.PumpImages()
	}
	if img := e.Image(1); img == nil || img.Source == nil || img.Pending {
		t.Fatalf("large sixel did not finish: %+v", img)
	}
}

func TestSixelDECSDMKeepsCursor(t *testing.T) {
	e := NewEmulator(20, 10)
	e.WriteString("\x1b[?80h\x1bPq\"1;1;6;6#0;2;100;0;0#0~\x1b\\")
	if y := e.CursorPosition().Y; y != 0 {
		t.Fatalf("DECSDM cursor row = %d, want 0", y)
	}
	e2 := NewEmulator(20, 10)
	e2.WriteString("\x1b[?80l\x1bPq\"1;1;6;6#0;2;100;0;0#0~\x1b\\")
	if y := e2.CursorPosition().Y; y == 0 {
		t.Fatalf("default sixel cursor did not advance")
	}
}

func TestKittyUnicodePlaceholder(t *testing.T) {
	e := NewEmulator(20, 10)
	e.WriteString("\x1b_Gi=42,f=100,a=t;" + pngBase64(t) + "\x1b\\")
	e.WriteString("\x1b_Gi=42,a=p,U=1,c=2,r=2\x1b\\")
	if v := e.VirtualPlacementFor(42, 0); v == nil || v.Columns != 2 || v.Rows != 2 {
		t.Fatalf("virtual placement = %+v", v)
	}
	e.WriteString("\x1b[38;2;0;0;42m")
	e.WriteString("\U0010EEEE\u0305\u0305\U0010EEEE\u0305\u030D")
	cell := e.CellAt(0, 0)
	if cell == nil || !IsPlaceholder(cell.Content) {
		t.Fatalf("placeholder cell = %+v", cell)
	}
	row, col, msb, ok := PlaceholderCell(cell.Content)
	if !ok || row != 0 || col != 0 || msb != -1 {
		t.Fatalf("placeholder coords = %d,%d,%d ok=%v", row, col, msb, ok)
	}
	id, ok := e.ImageIDForPlaceholder(cell.Style.Fg)
	if !ok || id != 42 {
		t.Fatalf("placeholder image id = %d ok=%v fg=%v", id, ok, cell.Style.Fg)
	}
}

func TestAnimatedGIFKeepsFrames(t *testing.T) {
	pal := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 200, 0, 255}}
	first := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	second := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	for i := range second.Pix {
		second.Pix[i] = 1
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	e := NewEmulator(20, 10)
	e.WriteString("\x1b]1337;File=inline=1:" + base64.StdEncoding.EncodeToString(buf.Bytes()) + "\x07")
	img := e.Image(1)
	if img == nil || len(img.Frames) != 2 || !img.HasAnimation() {
		t.Fatalf("animated gif = %+v", img)
	}
	if a, b := img.FrameAt(time.Now()), img.FrameAt(time.Now().Add(15*time.Millisecond)); a == b {
		t.Fatalf("gif frames did not advance")
	}
}

func TestKittyAnimationFrames(t *testing.T) {
	raw := bytes.Repeat([]byte{0xff, 0x00, 0x00}, 4)
	data := base64.StdEncoding.EncodeToString(raw)
	e := NewEmulator(20, 10)
	e.WriteString("\x1b_Gi=9,a=f,f=24,s=2,v=2;" + data + "\x1b\\")
	e.WriteString("\x1b_Gi=9,a=f,f=24,s=2,v=2;" + data + "\x1b\\")
	e.WriteString("\x1b_Gi=9,a=a,s=2\x1b\\")
	img := e.Image(9)
	if img == nil || len(img.Frames) != 2 || !img.HasAnimation() {
		t.Fatalf("kitty animation = %+v", img)
	}
}

func TestKittySharedMemory(t *testing.T) {
	dir := "/dev/shm"
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no /dev/shm")
	}
	name := "fletra-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	path := filepath.Join(dir, name)
	raw, err := base64.StdEncoding.DecodeString(pngBase64(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	e := NewEmulator(20, 10)
	e.SetLocal(true)
	encoded := base64.StdEncoding.EncodeToString([]byte("/" + name))
	e.WriteString(fmt.Sprintf("\x1b_Gi=7,f=100,t=s,S=%d;%s\x1b\\", len(raw), encoded))
	img := e.Image(7)
	if img == nil || img.Source == nil {
		t.Fatalf("shared memory image missing: %+v", img)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("shared memory object was not unlinked")
	}
}

func TestSoftReset(t *testing.T) {
	e := NewEmulator(20, 5)
	e.WriteString("\x1b[?5h\x1b[4 q\x1b[=3u\x1b[!p")
	if e.ReverseVideo() || e.CursorStyle() != 0 || e.KittyFlags() != 0 {
		t.Fatalf("soft reset left state: rev=%v style=%d kitty=%d", e.ReverseVideo(), e.CursorStyle(), e.KittyFlags())
	}
}

func TestOSCColorQueriesAndPalette(t *testing.T) {
	e := NewEmulator(10, 4)
	e.SetDefaultColors(color.RGBA{0x11, 0x22, 0x33, 0xff}, color.RGBA{0x44, 0x55, 0x66, 0xff}, color.RGBA{0x77, 0x88, 0x99, 0xff})
	e.WriteString("\x1b]4;1;rgb:12/34/56\x1b\\")
	if got, want := e.colorIndex(1), (color.RGBA{0x12, 0x34, 0x56, 0xff}); got != want {
		t.Fatalf("palette = %#v want %#v", got, want)
	}
	e.WriteString("\x1b]4;1;?\x07")
	if got := takeReplies(t, e); !strings.Contains(got, "rgb:1212/3434/5656") {
		t.Fatalf("OSC 4 query = %q", got)
	}
	e.WriteString("\x1b]10;?\x07\x1b]11;?\x07\x1b]12;?\x07")
	got := takeReplies(t, e)
	for _, want := range []string{"rgb:1111/2222/3333", "rgb:4444/5555/6666", "rgb:7777/8888/9999"} {
		if !strings.Contains(got, want) {
			t.Fatalf("default query %q missing %q", got, want)
		}
	}
	e.WriteString("\x1b]104;1\x07")
	if got, want := e.colorIndex(1), basicColors[1]; got != want {
		t.Fatalf("reset = %#v want %#v", got, want)
	}
}

func TestKittyFileMediaLocalOnly(t *testing.T) {
	e := NewEmulator(10, 4)
	path := filepath.Join(t.TempDir(), "pixel.png")
	data, _ := base64.StdEncoding.DecodeString(pngBase64(t))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	payload := base64.StdEncoding.EncodeToString([]byte(path))
	frame := "\x1b_Ga=T,t=f,f=100;" + payload + "\x1b\\"
	e.WriteString(frame)
	if len(e.Placements()) != 0 {
		t.Fatal("remote terminal accepted local file media")
	}
	e.SetLocal(true)
	e.WriteString(frame)
	if len(e.Placements()) != 1 {
		t.Fatal("local terminal did not read file media")
	}
}

func TestLargeImageDecodesOffThread(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 700, 700))
	seed := uint32(1)
	for i := 0; i < len(img.Pix); i++ {
		seed = seed*1664525 + 1013904223
		img.Pix[i] = uint8(seed >> 24)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() < asyncImageBytes {
		t.Fatalf("test png is only %d bytes", buf.Len())
	}
	e := NewEmulator(20, 8)
	e.WriteString("\x1b_Ga=T,f=100;" + base64.StdEncoding.EncodeToString(buf.Bytes()) + "\x1b\\")
	got := e.Image(1)
	if got == nil || !got.Pending || len(e.Placements()) != 1 {
		t.Fatalf("reserved image = %+v placements=%d", got, len(e.Placements()))
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		e.PumpImages()
		if img := e.Image(1); img != nil && !img.Pending && img.Source != nil {
			if len(e.Placements()) != 1 {
				t.Fatal("placement lost after decode")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("image did not decode")
}

func TestPrivateCSIIsNotSGR(t *testing.T) {
	e := NewEmulator(20, 4)
	e.WriteString("\x1b[>4m")
	e.WriteString("a")
	if got := e.CellAt(0, 0).Style.Underline; got != 0 {
		t.Fatalf("CSI > 4 m set underline %d", got)
	}
	e.WriteString("\x1b[>4;2m")
	e.WriteString("b")
	if got := e.CellAt(1, 0).Style.Underline; got != 0 {
		t.Fatalf("CSI > 4;2 m set underline %d", got)
	}
	e.WriteString("\x1b[4m")
	e.WriteString("c")
	if got := e.CellAt(2, 0).Style.Underline; got != 1 {
		t.Fatalf("SGR 4 underline = %d", got)
	}
	e.WriteString("\x1b[>4m")
	e.WriteString("d")
	if got := e.CellAt(3, 0).Style.Underline; got != 1 {
		t.Fatalf("CSI > 4 m cleared underline: %d", got)
	}
	e.WriteString("\x1b[24m")
	e.WriteString("e")
	if got := e.CellAt(4, 0).Style.Underline; got != 0 {
		t.Fatalf("SGR 24 underline = %d", got)
	}
}

func TestClaudeKeyboardSetupDoesNotUnderline(t *testing.T) {
	e := NewEmulator(20, 4)
	e.WriteString("\x1b[<u\x1b[>5u\x1b[>4;2m")
	if got := e.KittyFlags(); got != 5 {
		t.Fatalf("kitty flags = %d", got)
	}
	e.WriteString("\x1b[>4m")
	e.WriteString("ok")
	if got := e.CellAt(0, 0).Style.Underline; got != 0 {
		t.Fatalf("Claude setup left underline %d", got)
	}
	if got := e.KittyFlags(); got != 5 {
		t.Fatalf("modifyOtherKeys changed kitty flags to %d", got)
	}
}
