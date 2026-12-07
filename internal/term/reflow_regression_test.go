package term

import (
	"strings"
	"testing"
)

func TestReflowTrailingWideTrimmedLine(t *testing.T) {
	e := NewEmulator(43, 1)
	want := strings.Repeat("a", 14) + "中"
	e.WriteString(want + "\r\nx")
	e.Resize(138, 1)
	if got := allText(e); !strings.Contains(got, want) {
		t.Fatalf("wide trailing line lost after widen: %q", got)
	}
	e.Resize(43, 1)
	if got := allText(e); !strings.Contains(got, want) {
		t.Fatalf("wide trailing line lost after shrink: %q", got)
	}
}
