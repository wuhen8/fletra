package term

import (
	"strings"
	"testing"
)

// BenchmarkReflow50kLines keeps the resize path honest at the size where a
// full history rewrap is visible: 50,000 lines, alternating widths so every
// row is rebuilt, not just the visible screen.
func BenchmarkReflow50kLines(b *testing.B) {
	var src strings.Builder
	for i := 0; i < 50000; i++ {
		src.WriteString("0123456789abcdefghijklmnopqrstuvwxyz\r\n")
	}
	for i := 0; i < b.N; i++ {
		e := NewEmulator(80, 24)
		e.SetScrollbackSize(50000)
		_, _ = e.WriteString(src.String())
		b.StartTimer()
		e.Resize(100, 24)
		e.Resize(80, 24)
		b.StopTimer()
	}
}
