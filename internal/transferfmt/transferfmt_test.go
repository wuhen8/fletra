package transferfmt

import "testing"

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:           "0 B",
		1023:        "1023 B",
		1024:        "1.0 KB",
		1024 * 1024: "1.0 MB",
		1536 * 1024: "1.5 MB",
		1 << 50:     "1.0 PB",
	}
	for in, want := range cases {
		if got := HumanBytes(in); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSpeedAndETALabels(t *testing.T) {
	if SpeedLabel(0) != "" || SpeedLabel(-1) != "" {
		t.Fatal("non-positive speed should have no label")
	}
	if SpeedLabel(2048) != "2.0 KB/s" {
		t.Fatalf("SpeedLabel = %q", SpeedLabel(2048))
	}
	if ETALabel(100, 0) != "" || ETALabel(0, 100) != "" {
		t.Fatal("non-positive input should have no ETA")
	}
	if ETALabel(50, 100) == "" {
		t.Fatal("sub-second ETA should still be labelled")
	}
}
