package termproto

import (
	"fmt"
	"strings"
	"testing"
)

func TestKittyKeySequence(t *testing.T) {
	ev := Event{Kind: KindDown, Key: KeyA, Mods: ModCtrl}
	if got, ok := KittyKeySequence(ev, 1, false); !ok || got != "\x1b[97;5u" {
		t.Fatalf("ctrl+a = %q %v", got, ok)
	}
	if _, ok := KittyKeySequence(ev, 0, false); ok {
		t.Fatal("encoded without kitty flags")
	}
	ev.Kind = KindUp
	if got, ok := KittyKeySequence(ev, 3, true); !ok || got != "\x1b[97;5:3u" {
		t.Fatalf("release = %q %v", got, ok)
	}
	esc := Event{Kind: KindDown, Key: KeyEscape}
	if got, ok := KittyKeySequence(esc, 1, false); !ok || got != "\x1b[27;1u" {
		t.Fatalf("escape = %q %v", got, ok)
	}
}

func TestKittyKeyboardExtendedFlags(t *testing.T) {
	ev := Event{Kind: KindDown, Key: KeyA, Text: "a"}
	if got, ok := KittyKeySequence(ev, 8, false); !ok || got != "\x1b[97;1u" {
		t.Fatalf("all keys = %q %v", got, ok)
	}
	if got, ok := KittyKeySequence(ev, 16, false); !ok || got != "\x1b[97;1;97u" {
		t.Fatalf("associated text = %q %v", got, ok)
	}
	ev.Mods = ModShift
	if got, ok := KittyKeySequence(ev, 4, false); !ok || got != "\x1b[97:65;2u" {
		t.Fatalf("alternate keys = %q %v", got, ok)
	}
}

func TestKittyFunctionalKeySequence(t *testing.T) {
	cases := []struct {
		name string
		ev   Event
		want string
	}{
		{"up", Event{Key: KeyUp}, "\x1b[1;1A"},
		{"down", Event{Key: KeyDown}, "\x1b[1;1B"},
		{"left", Event{Key: KeyLeft}, "\x1b[1;1D"},
		{"right", Event{Key: KeyRight}, "\x1b[1;1C"},
		{"home", Event{Key: KeyHome}, "\x1b[1;1H"},
		{"end", Event{Key: KeyEnd}, "\x1b[1;1F"},
		{"insert", Event{Key: KeyInsert}, "\x1b[2;1~"},
		{"delete", Event{Key: KeyDelete}, "\x1b[3;1~"},
		{"pageup", Event{Key: KeyPageUp}, "\x1b[5;1~"},
		{"pagedown", Event{Key: KeyPageDown}, "\x1b[6;1~"},
		{"f1", Event{Key: KeyF1}, "\x1b[1;1P"},
		{"f3", Event{Key: KeyF3}, "\x1b[13;1~"},
		{"f5", Event{Key: KeyF5}, "\x1b[15;1~"},
		{"ctrl-down", Event{Key: KeyDown, Mods: ModCtrl}, "\x1b[1;5B"},
	}
	for _, tc := range cases {
		tc.ev.Kind = KindDown
		if got, ok := KittyKeySequence(tc.ev, 5, false); !ok || got != tc.want {
			t.Fatalf("%s = %q %v, want %q", tc.name, got, ok, tc.want)
		}
	}
	down := Event{Kind: KindUp, Key: KeyDown}
	if got, ok := KittyKeySequence(down, 7, true); !ok || got != "\x1b[1;1:3B" {
		t.Fatalf("release down = %q %v", got, ok)
	}
}

func TestKeySequenceLegacy(t *testing.T) {
	cases := []struct {
		ev   Event
		app  bool
		want string
	}{
		{Event{Key: KeyUp}, false, "\x1b[A"},
		{Event{Key: KeyUp}, true, "\x1bOA"},
		{Event{Key: KeyLeft, Mods: ModCtrl}, false, "\x1b[1;5D"},
		{Event{Key: KeyF1}, false, "\x1bOP"},
		{Event{Key: KeyF5, Mods: ModShift}, false, "\x1b[15;2~"},
		{Event{Key: KeyBackspace}, false, "\x7f"},
		{Event{Key: KeyBackspace, Mods: ModAlt}, false, "\x1b\x7f"},
		{Event{Key: KeyTab, Mods: ModShift}, false, "\x1b[Z"},
		{Event{Key: KeyEnter, Mods: ModAlt}, false, "\x1b\r"},
		{Event{Key: KeyA}, false, ""},
	}
	for _, tc := range cases {
		if got := KeySequence(tc.ev, tc.app); got != tc.want {
			t.Fatalf("%+v app=%v = %q, want %q", tc.ev, tc.app, got, tc.want)
		}
	}
}

func TestMouseAndPaste(t *testing.T) {
	modes := RemoteModes{URXVT: true}
	if got := string(WheelMouseBytes(true, 2, 3, &modes)); got != "\x1b[96;3;4M" {
		t.Fatalf("1015 wheel = %q", got)
	}
	modes = RemoteModes{SGR: true}
	if got := string(WheelMouseBytes(false, 2, 3, &modes)); got != "\x1b[<65;3;4M" {
		t.Fatalf("sgr wheel = %q", got)
	}
	if got := string(PasteBytes("a\nb", false)); got != "a\nb" {
		t.Fatalf("plain paste = %q", got)
	}
	if got := string(PasteBytes("a\nb", true)); got != "\x1b[200~a\nb\x1b[201~" {
		t.Fatalf("bracketed paste = %q", got)
	}
	got := string(MouseUTF8(0, 300, 2))
	if got != "\x1b[M"+string(rune(32))+string(rune(333))+string(rune(35)) {
		t.Fatalf("utf8 mouse = %q", got)
	}
	if _, ok := MouseReport(0, 1, 1, false, false, &RemoteModes{}); ok {
		t.Fatal("report enabled without mouse mode")
	}
	sgr := RemoteModes{SGR: true, MouseNormal: true}
	if seq, ok := MouseReport(0, 1, 1, false, true, &sgr); !ok || string(seq) != "\x1b[<0;2;2m" {
		t.Fatalf("sgr release = %q %v", seq, ok)
	}
	if b, ok := XtermMouseButton(1); !ok || b != 2 {
		t.Fatalf("right button = %d %v", b, ok)
	}
}

func TestRemoteModeScan(t *testing.T) {
	var m RemoteModes
	m.Reset()
	m.Scan([]byte("\x1b[?1015h\x1b[?2004h\x1b[?1006l"))
	if !m.URXVT || !m.Bracketed || m.SGR {
		t.Fatalf("modes = %+v", m)
	}
	m.Scan([]byte("\x1b[?1000h\x1b[?1006h"))
	if !m.Reporting() || !m.SGR {
		t.Fatalf("modes = %+v", m)
	}
}

func TestWin32Protocol(t *testing.T) {
	got := Win32ScanCode(Event{Kind: KindDown, Key: KeyA, Code: CodeKeyA})
	if got != 0x1E {
		t.Fatalf("scan code = %#x", got)
	}
	pkt, ok := Win32KeyPacket(Event{Kind: KindDown, Key: KeyLeft, Code: CodeArrowLeft})
	if !ok || !strings.Contains(string(pkt), "\x1b[37;75;") {
		t.Fatalf("win32 packet = %q", pkt)
	}
	cases := []struct {
		ev   Event
		vk   int
		scan int
	}{
		{Event{Code: CodeContextMenu, Key: KeyContextMenu}, 0x5D, 0x5D},
		{Event{Code: CodeNumpad7}, 0x67, 0x47},
		{Event{Code: CodeNumpadAdd}, 0x6B, 0x4E},
		{Event{Code: CodePrintScreen}, 0x2C, 0x37},
		{Event{Code: CodeAudioVolumeUp}, 0xAF, 0},
		{Event{Code: CodeF13}, 0x7C, 0x64},
	}
	for _, c := range cases {
		if got := Win32VirtualKey(c.ev); got != c.vk {
			t.Fatalf("%v vk = %#x want %#x", c.ev.Code, got, c.vk)
		}
		if got := Win32ScanCode(c.ev); got != c.scan {
			t.Fatalf("%v scan = %#x want %#x", c.ev.Code, got, c.scan)
		}
	}
	if got := fmt.Sprintf("%d", Win32ControlState(Event{Mods: ModShift | ModCtrl | ModAlt, Code: CodeAltRight, Key: KeyTab})); got != "25" {
		t.Fatalf("control state = %s", got)
	}
}
