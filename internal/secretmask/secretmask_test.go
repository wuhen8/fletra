package secretmask

import "testing"

func TestMaskerAcrossChunks(t *testing.T) {
	var m Masker
	m.Add("123", "long-secret", "", "123")
	if got := string(m.Filter([]byte("before 12"))); got != "before " {
		t.Fatalf("first chunk = %q", got)
	}
	if got := string(m.Filter([]byte("3 after"))); got != "*** after" {
		t.Fatalf("second chunk = %q", got)
	}
	if got := string(m.Flush()); got != "" {
		t.Fatalf("flush = %q", got)
	}
	if got := string(m.Filter([]byte("tail 12"))); got != "tail " {
		t.Fatalf("partial chunk = %q", got)
	}
	if got := string(m.Flush()); got != "12" {
		t.Fatalf("flush partial = %q", got)
	}
	if got := m.Redact("echo 123 / long-secret"); got != "echo *** / ***" {
		t.Fatalf("redact = %q", got)
	}
}

func TestMaskerNoValuesPassesThrough(t *testing.T) {
	var m Masker
	in := []byte("plain text")
	if got := string(m.Filter(in)); got != "plain text" {
		t.Fatalf("filter = %q", got)
	}
	if got := string(m.Flush()); got != "" {
		t.Fatalf("flush = %q", got)
	}
}
