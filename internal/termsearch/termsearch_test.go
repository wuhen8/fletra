package termsearch

import "testing"

func TestFindPlain(t *testing.T) {
	got, ok := Find("foo FOO 中文", "FOO", false, false, 0)
	if !ok || len(got) != 2 || got[0] != (Range{0, 3}) || got[1] != (Range{4, 7}) {
		t.Fatalf("insensitive = %+v, %v", got, ok)
	}
	got, _ = Find("foo FOO 中文", "FOO", false, true, 0)
	if len(got) != 1 || got[0] != (Range{4, 7}) {
		t.Fatalf("sensitive = %+v", got)
	}
	got, _ = Find("中文foo中", "foo", false, true, 0)
	if len(got) != 1 || got[0] != (Range{2, 5}) {
		t.Fatalf("rune offsets = %+v", got)
	}
}

func TestFindRegex(t *testing.T) {
	got, ok := Find("foo123 FOO", `foo\d+`, true, false, 0)
	if !ok || len(got) != 1 || got[0] != (Range{0, 6}) {
		t.Fatalf("regex = %+v, %v", got, ok)
	}
	if _, ok := Find("x", "(", true, false, 0); ok {
		t.Fatal("invalid regex accepted")
	}
	got, _ = Find("aaa", "a", false, true, 2)
	if len(got) != 2 {
		t.Fatalf("limit ignored: %+v", got)
	}
}
