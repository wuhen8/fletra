package term

import (
	"math/rand"
	"strings"
	"testing"
)

func TestReflowFuzzTextPreserved(t *testing.T) {
	alphabet := []string{"a", "b", "C", "中", "文", "😀", "é", "e\u0301", "あ", "1"}
	rng := rand.New(rand.NewSource(1))
	for c := 0; c < 100; c++ {
		var b strings.Builder
		n := 30 + rng.Intn(120)
		for i := 0; i < n; i++ {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		want := b.String()
		e := NewEmulator(40, 6)
		e.WriteString(want)
		for step := 0; step < 6; step++ {
			w := 3 + rng.Intn(35)
			h := 3 + rng.Intn(8)
			e.Resize(w, h)
			var got strings.Builder
			for i := 0; i < e.ScrollbackLen(); i++ {
				var row strings.Builder
				for _, cell := range e.Scrollback().line(i) {
					if cell.Width != 0 {
						row.WriteString(cell.Content)
					}
				}
				got.WriteString(strings.TrimRight(row.String(), " "))
			}
			for _, row := range screenText(e) {
				got.WriteString(row)
			}
			if got.String() != want {
				t.Fatalf("case %d step %d w=%d h=%d\nwant %q\ngot  %q", c, step, w, h, want, got.String())
			}
		}
	}
}
