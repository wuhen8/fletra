package term

import "testing"

func TestScrollbackRingDropsOldest(t *testing.T) {
	sb := newScrollback(3)
	for _, text := range []string{"one", "two", "three", "four", "five"} {
		sb.push([]Cell{{Content: text, Width: 1}}, false, 20)
	}
	if sb.len() != 3 {
		t.Fatalf("len = %d", sb.len())
	}
	if got := sb.line(0)[0].Content; got != "three" {
		t.Fatalf("oldest = %q, want three", got)
	}
	if got := sb.line(2)[0].Content; got != "five" {
		t.Fatalf("newest = %q, want five", got)
	}
	if sb.droppedLines() != 2 {
		t.Fatalf("dropped = %d", sb.droppedLines())
	}
	if sb.bytesUsed() <= 0 || sb.budget() < sb.bytesUsed() {
		t.Fatalf("bytes = %d budget = %d", sb.bytesUsed(), sb.budget())
	}
}

func TestReflowMapsAnchors(t *testing.T) {
	e := NewEmulator(10, 4)
	e.WriteString("abcdefghijK")
	if got := e.main.lines[1][0].Content; got != "K" {
		t.Fatalf("second row = %q", got)
	}
	e.Resize(20, 4)
	if line, x, ok := e.MapMainAnchor(0, 5); !ok || line != 0 || x != 5 {
		t.Fatalf("anchor 0,5 = %d,%d,%v", line, x, ok)
	}
	if line, x, ok := e.MapMainAnchor(1, 0); !ok || line != 0 || x != 10 {
		t.Fatalf("anchor 1,0 = %d,%d,%v", line, x, ok)
	}
	if got := e.main.lines[0][10].Content; got != "K" {
		t.Fatalf("reflow cell = %q", got)
	}
}

func TestAltScreenAfterGrowthHasLineIDs(t *testing.T) {
	e := NewEmulator(80, 24)
	for _, height := range []int{25, 30, 20, 33} {
		e.Resize(80, height)
		e.WriteString("\x1b[?1049h")
		if e.alt.h != height || len(e.alt.ids) != height || len(e.alt.lines) != height || len(e.alt.wrapped) != height {
			t.Fatalf("height %d: alt h=%d ids=%d lines=%d wrapped=%d", height, e.alt.h, len(e.alt.ids), len(e.alt.lines), len(e.alt.wrapped))
		}
		e.WriteString("\x1b[?1049l")
	}
}

func TestScrollbackSetMaxPreservesHistory(t *testing.T) {
	sb := newScrollback(3)
	for _, text := range []string{"one", "two", "three", "four", "five"} {
		sb.push([]Cell{{Content: text, Width: 1}}, false, 20)
	}
	sb.setMax(5)
	if sb.len() != 3 || sb.droppedLines() != 2 {
		t.Fatalf("after grow: len=%d dropped=%d", sb.len(), sb.droppedLines())
	}
	if got := sb.line(0)[0].Content; got != "three" {
		t.Fatalf("oldest after grow = %q", got)
	}
	for _, text := range []string{"six", "seven"} {
		sb.push([]Cell{{Content: text, Width: 1}}, false, 20)
	}
	sb.setMax(2)
	if sb.len() != 2 || sb.droppedLines() != 5 {
		t.Fatalf("after shrink: len=%d dropped=%d", sb.len(), sb.droppedLines())
	}
	if got := sb.line(0)[0].Content; got != "six" {
		t.Fatalf("oldest after shrink = %q", got)
	}
	if got := sb.line(1)[0].Content; got != "seven" {
		t.Fatalf("newest after shrink = %q", got)
	}
}

func TestScrollbackHonorsConfiguredLineCountAtDesktopWidth(t *testing.T) {
	sb := newScrollback(defaultScrollback)
	for i := 0; i < defaultScrollback+1; i++ {
		line := []Cell{{Content: "x", Width: 1}}
		sb.push(line, false, historyBudgetCols)
	}
	if sb.len() != defaultScrollback {
		t.Fatalf("len = %d, want %d (budget %d, used %d)", sb.len(), defaultScrollback, sb.budget(), sb.bytesUsed())
	}
	if sb.droppedLines() != 1 {
		t.Fatalf("dropped = %d, want 1", sb.droppedLines())
	}
}

func TestScrollbackKeepsLinesScrolledOutOfAnchoredRegion(t *testing.T) {
	e := NewEmulator(20, 10)
	for i := 0; i < 12; i++ {
		e.WriteString("pre\r\n")
	}
	before := e.ScrollbackLen()
	e.WriteString("\x1b7\x1b[0;9r")
	e.WriteString("\x1b[10;1Hprogress")
	e.WriteString("\x1b[9;1H")
	for i := 0; i < 50; i++ {
		e.WriteString("apt " + string(rune('a'+i%26)) + "\r\n")
	}
	e.WriteString("\x1b8\x1b[r")
	after := e.ScrollbackLen()
	if after-before < 49 {
		t.Fatalf("scrollback grew by %d, want at least 49", after-before)
	}
	if got := screenText(e)[9]; got != "progress" {
		t.Fatalf("bottom progress row = %q, want progress", got)
	}
	found := false
	for i := 0; i < after; i++ {
		var b []byte
		for _, c := range e.Scrollback().line(i) {
			if c.Width > 0 && c.Content != "" {
				b = append(b, c.Content...)
			}
		}
		if string(b) == "apt a" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("apt output missing from scrollback (len=%d)", after)
	}
}
