package termosc

import "testing"

func TestScannerSplitsAcrossChunks(t *testing.T) {
	var s Scanner
	type seq struct {
		code    int
		payload string
	}
	var got []seq
	feed := func(p string) {
		s.Scan([]byte(p), func(code int, payload string) {
			got = append(got, seq{code, payload})
		})
	}
	feed("before\x1b]0;My ")
	feed("Title\x07after\x1b]7;file://host/tmp\x1b\\")
	if len(got) != 2 || got[0].code != 0 || got[0].payload != "My Title" || got[1].code != 7 || got[1].payload != "file://host/tmp" {
		t.Fatalf("got %+v", got)
	}
	s.Reset()
	feed("\x1b]2;x\x07")
	if len(got) != 3 {
		t.Fatalf("after reset got %+v", got)
	}
}

func TestScannerDropsOversizedSequence(t *testing.T) {
	var s Scanner
	var got []int
	s.Scan([]byte("\x1b]52;"+string(make([]byte, 129*1024))+"\x07\x1b]0;ok\x07"), func(code int, _ string) {
		got = append(got, code)
	})
	if len(got) != 1 || got[0] != 0 {
		t.Fatalf("got codes %v", got)
	}
}
