package term

import (
	"strconv"
	"strings"
	"testing"
)

func screenText(e *Emulator) []string {
	out := make([]string, 0, e.Height())
	for y := 0; y < e.Height(); y++ {
		var b strings.Builder
		for x := 0; x < e.Width(); x++ {
			c := e.CellAt(x, y)
			if c == nil || c.Width == 0 {
				continue
			}
			if c.Content == "" {
				b.WriteByte(' ')
			} else {
				b.WriteString(c.Content)
				if c.Width > 1 {
					x += c.Width - 1
				}
			}
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

func TestPrintAndCursor(t *testing.T) {
	e := NewEmulator(10, 4)
	e.WriteString("hello\r\nworld")
	got := screenText(e)
	if got[0] != "hello" || got[1] != "world" {
		t.Fatalf("screen = %q", got)
	}
	pos := e.CursorPosition()
	if pos.X != 5 || pos.Y != 1 {
		t.Fatalf("cursor = %d,%d", pos.X, pos.Y)
	}
}

func TestWrapAndReflow(t *testing.T) {
	e := NewEmulator(10, 5)
	e.WriteString("abcdefghijklmnopqrstuvwxyz")
	got := screenText(e)
	if got[0] != "abcdefghij" || got[1] != "klmnopqrst" || got[2] != "uvwxyz" {
		t.Fatalf("before = %q", got)
	}
	e.Resize(20, 5)
	got = screenText(e)
	if got[0] != "abcdefghijklmnopqrst" || got[1] != "uvwxyz" {
		t.Fatalf("after widen = %q", got)
	}
	e.Resize(10, 5)
	got = screenText(e)
	if got[0] != "abcdefghij" || got[1] != "klmnopqrst" || got[2] != "uvwxyz" {
		t.Fatalf("after shrink = %q", got)
	}
}

func TestExplicitNewlinesDoNotMerge(t *testing.T) {
	e := NewEmulator(10, 5)
	e.WriteString("one\r\ntwo\r\nthree")
	e.Resize(20, 5)
	got := screenText(e)
	if got[0] != "one" || got[1] != "two" || got[2] != "three" {
		t.Fatalf("lines merged: %q", got)
	}
}

func TestAltScreen(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("main")
	e.WriteString("\x1b[?1049h")
	if !e.IsAltScreen() {
		t.Fatal("alt screen not active")
	}
	e.WriteString("alt")
	if got := screenText(e); got[0] != "alt" {
		t.Fatalf("alt text = %q", got)
	}
	e.WriteString("\x1b[?1049l")
	if e.IsAltScreen() {
		t.Fatal("alt screen still active")
	}
	if got := screenText(e); got[0] != "main" {
		t.Fatalf("main text = %q", got)
	}
}

func TestSGRColor(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("\x1b[31mred\x1b[0m plain")
	c := e.CellAt(0, 0)
	if c == nil || c.Style.Fg == nil {
		t.Fatal("red cell has no foreground")
	}
	if c := e.CellAt(4, 0); c == nil || c.Style.Fg != nil {
		t.Fatal("reset cell kept color")
	}
}

func TestWideAndCombining(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("中文e\u0301")
	got := screenText(e)
	if got[0] != "中文e\u0301" {
		t.Fatalf("screen = %q", got)
	}
	c := e.CellAt(0, 0)
	if c == nil || c.Width != 2 || c.Content != "中" {
		t.Fatalf("wide cell = %#v", c)
	}
}

func TestScrollbackAndReflow(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("0123456789abcdefghij\r\nsecond\r\nthird\r\nfourth")
	if e.ScrollbackLen() == 0 {
		t.Fatal("no scrollback")
	}
	e.Resize(20, 3)
	found := false
	for i := 0; i < e.ScrollbackLen(); i++ {
		var b strings.Builder
		line := e.Scrollback().line(i)
		for _, c := range line {
			if c.Width == 0 {
				continue
			}
			b.WriteString(c.Content)
		}
		if strings.TrimRight(b.String(), " ") == "0123456789abcdefghij" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reflowed history missing, len=%d", e.ScrollbackLen())
	}
}

func TestEraseAndScrollRegion(t *testing.T) {
	e := NewEmulator(10, 4)
	e.WriteString("1\r\n2\r\n3\r\n4")
	e.WriteString("\x1b[2;1H\x1b[2J")
	if len(screenText(e)) != 4 || screenText(e)[0] != "" {
		t.Fatalf("ED2 screen = %q", screenText(e))
	}
	if e.ScrollbackLen() == 0 {
		t.Fatal("ED2 did not save the visible screen to history")
	}
	e.WriteString("\x1b[2J\x1b[Habc\x1b[2;3r\x1b[3;1H\nX")
	got := screenText(e)
	if got[0] != "abc" || got[2] != "X" {
		t.Fatalf("scroll region = %q", got)
	}
}

func TestQueriesDoNotBlock(t *testing.T) {
	e := NewEmulator(10, 4)
	done := make(chan struct{})
	go func() {
		e.WriteString("\x1b[6n\x1b[c")
		close(done)
	}()
	<-done
	buf := make([]byte, 64)
	n, err := e.Read(buf)
	if err != nil || n == 0 {
		t.Fatalf("read = %d, %v", n, err)
	}
	if !strings.Contains(string(buf[:n]), "R") || !strings.Contains(string(buf[:n]), "c") {
		t.Fatalf("replies = %q", buf[:n])
	}
}

func TestOSC8Link(t *testing.T) {
	e := NewEmulator(20, 2)
	e.WriteString("\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\ text")
	c := e.CellAt(0, 0)
	if c == nil || c.Link.URL != "https://example.com" {
		t.Fatalf("link cell = %#v", c)
	}
	if c := e.CellAt(5, 0); c == nil || c.Link.URL != "" {
		t.Fatalf("link leaked to %#v", c)
	}
}

func TestExactWidthLineKeepsNewline(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("0123456789\r\nnext")
	e.Resize(20, 3)
	got := screenText(e)
	if got[0] != "0123456789" || got[1] != "next" {
		t.Fatalf("exact-width line merged: %q", got)
	}
}

func TestInsertMode(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("abcdef\x1b[4h\x1b[1;2HXY")
	if got := screenText(e)[0]; got != "aXYbcdef" {
		t.Fatalf("insert mode = %q", got)
	}
}

func TestOriginMode(t *testing.T) {
	e := NewEmulator(10, 6)
	e.WriteString("\x1b[2;4r\x1b[?6h\x1b[HX")
	if got := screenText(e)[1]; got != "X" {
		t.Fatalf("origin home = %q", screenText(e))
	}
}

func TestReflowScrolledWrap(t *testing.T) {
	e := NewEmulator(10, 3)
	for i := 0; i < 6; i++ {
		e.WriteString("abcdefghijklmno\r\n")
	}
	e.Resize(20, 3)
	var all strings.Builder
	for i := 0; i < e.ScrollbackLen(); i++ {
		for _, c := range e.Scrollback().line(i) {
			if c.Width > 0 {
				all.WriteString(c.Content)
			}
		}
		all.WriteByte('\n')
	}
	for y := 0; y < e.Height(); y++ {
		for x := 0; x < e.Width(); x++ {
			if c := e.CellAt(x, y); c != nil && c.Width > 0 {
				all.WriteString(c.Content)
			}
		}
		all.WriteByte('\n')
	}
	if !strings.Contains(all.String(), "abcdefghijklmno") {
		t.Fatalf("reflow lost content: %q", all.String())
	}
}

func allText(e *Emulator) string {
	var b strings.Builder
	for i := 0; i < e.ScrollbackLen(); i++ {
		for _, c := range e.Scrollback().line(i) {
			if c.Width > 0 && c.Content != "" {
				b.WriteString(c.Content)
			}
		}
	}
	for _, row := range screenText(e) {
		b.WriteString(strings.TrimRight(row, " "))
	}
	return b.String()
}

func TestReflowWideWrapLossless(t *testing.T) {
	e := NewEmulator(10, 4)
	long := strings.Repeat("中文abc", 12)
	e.WriteString(long + "\r\nend")
	e.Resize(7, 4)
	got := allText(e)
	if strings.Count(got, "中文abc") != 12 || !strings.Contains(got, "end") || strings.Contains(got, " ") {
		t.Fatalf("wide reflow damaged text: %q", got)
	}
	e.Resize(20, 4)
	got = allText(e)
	if strings.Count(got, "中文abc") != 12 || !strings.Contains(got, "end") || strings.Contains(got, " ") {
		t.Fatalf("wide reflow back damaged text: %q", got)
	}
}

func TestReflowCursorAnchor(t *testing.T) {
	e := NewEmulator(10, 4)
	e.WriteString("0123456789abc")
	// cursor should be at row 1, column 3
	e.Resize(5, 4)
	if p := e.CursorPosition(); p.X != 4 || p.Y != 2 {
		t.Fatalf("cursor after narrow = %d,%d", p.X, p.Y)
	}
	e.Resize(10, 4)
	if p := e.CursorPosition(); p.X != 4 || p.Y != 1 {
		t.Fatalf("cursor after wide = %d,%d", p.X, p.Y)
	}
}

func TestStringSkipsWidePlaceholder(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("中文")
	if got := e.String(); got != "中文" {
		t.Fatalf("String = %q", got)
	}
}

func TestAltResizeDoesNotReflow(t *testing.T) {
	e := NewEmulator(10, 3)
	e.WriteString("\x1b[?1049h0123456789abc")
	e.Resize(5, 3)
	if p := e.CursorPosition(); p.Y != 1 || p.X != 3 {
		t.Fatalf("alt cursor = %d,%d", p.X, p.Y)
	}
	e.WriteString("\x1b[?1049l")
	if got := screenText(e)[0]; got != "" {
		t.Fatalf("main got alt text: %q", got)
	}
}

func TestReflowHeightShrinkKeepsCursor(t *testing.T) {
	e := NewEmulator(10, 20)
	for i := 0; i < 20; i++ {
		e.WriteString("line" + strconv.Itoa(i) + "\r\n")
	}
	e.WriteString("prompt")
	t.Logf("before hist=%d cur=%d,%d rows=%q", e.ScrollbackLen(), e.CursorPosition().X, e.CursorPosition().Y, screenText(e))
	e.Resize(10, 8)
	t.Logf("after hist=%d cur=%d,%d rows=%q", e.ScrollbackLen(), e.CursorPosition().X, e.CursorPosition().Y, screenText(e))
	if p := e.CursorPosition(); p.Y != 7 {
		t.Fatalf("cursor row after height shrink = %d", p.Y)
	}
	if got := screenText(e)[7]; !strings.HasPrefix(got, "prompt") {
		t.Fatalf("prompt not at bottom: %q", screenText(e))
	}
}

func TestWideCharOverwriteAndErase(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("中A")
	e.WriteString("\r\x1b[Cx") // overwrite the second half of 中
	got := screenText(e)[0]
	if strings.Contains(got, "中") || !strings.Contains(got, "x") {
		t.Fatalf("overwrite placeholder = %q", got)
	}
	e.WriteString("\r\x1b[2K中B\r\x1b[C\x1b[X") // erase second half only
	if got := screenText(e)[0]; strings.Contains(got, "中") {
		t.Fatalf("erase placeholder = %q", got)
	}
}

func TestCombiningStaysWithAdjacentBase(t *testing.T) {
	e := NewEmulator(10, 2)
	e.WriteString("a")
	e.WriteString("\r\n\u0301") // combining mark after moving to the next line
	if got := screenText(e)[0]; got != "a" {
		t.Fatalf("combining leaked to previous line: %q", got)
	}
}

func TestScreenDiff(t *testing.T) {
	e := NewEmulator(20, 4)
	e.WriteString("hello")
	before := e.SnapshotMain()
	if got := e.DiffMain(before); len(got) != 0 {
		t.Fatalf("unchanged diff = %d rows", len(got))
	}
	e.WriteString(" world")
	diff := e.DiffMain(before)
	if len(diff) != 1 || diff[0].Row != 0 {
		t.Fatalf("diff = %+v", diff)
	}
	if got := e.String(); got != "hello world" {
		t.Fatalf("screen = %q", got)
	}
}
