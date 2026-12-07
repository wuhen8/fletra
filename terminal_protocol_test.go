package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wuhen8/fletra/internal/term"
)

func TestKittyKeySequence(t *testing.T) {
	ev := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Mods: ui.Ctrl}
	if got, ok := kittyKeySequence(ev, 1, false); !ok || got != "\x1b[97;5u" {
		t.Fatalf("ctrl+a = %q %v", got, ok)
	}
	if _, ok := kittyKeySequence(ev, 0, false); ok {
		t.Fatal("encoded without kitty flags")
	}
	ev.Kind = ui.InputKeyUp
	if got, ok := kittyKeySequence(ev, 3, true); !ok || got != "\x1b[97;5:3u" {
		t.Fatalf("release = %q %v", got, ok)
	}
	esc := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape}
	if got, ok := kittyKeySequence(esc, 1, false); !ok || got != "\x1b[27;1u" {
		t.Fatalf("escape = %q %v", got, ok)
	}
}

func TestMouse1015AndBracketedPaste(t *testing.T) {
	modes := termRemoteModes{urxvt: true}
	if got := string(wheelMouseBytes(true, 2, 3, &modes)); got != "\x1b[96;3;4M" {
		t.Fatalf("1015 wheel = %q", got)
	}
	modes = termRemoteModes{sgr: true}
	if got := string(wheelMouseBytes(false, 2, 3, &modes)); got != "\x1b[<65;3;4M" {
		t.Fatalf("sgr wheel = %q", got)
	}
	ts := &termState{}
	if got := string(pasteBytes(ts, "a\nb")); got != "a\nb" {
		t.Fatalf("plain paste = %q", got)
	}
	ts.modes.bracketed = true
	if got := string(pasteBytes(ts, "a\nb")); got != "\x1b[200~a\nb\x1b[201~" {
		t.Fatalf("bracketed paste = %q", got)
	}
}

func TestRemoteModeScan(t *testing.T) {
	var m termRemoteModes
	m.reset()
	m.scan([]byte("\x1b[?1015h\x1b[?2004h\x1b[?1006l"))
	if !m.urxvt || !m.bracketed || m.sgr {
		t.Fatalf("modes = %+v", m)
	}
}

func TestPromptMarkLifecycle(t *testing.T) {
	var ts termState
	ts.emu = term.NewEmulator(20, 5)
	ts.handlePromptMark("A")
	ts.emu.WriteString("$ ")
	ts.handlePromptMark("B")
	ts.emu.WriteString("echo hi\r\n")
	ts.handlePromptMark("C")
	ts.handlePromptMark("D;0")
	if len(ts.prompts) != 1 {
		t.Fatalf("prompts = %+v", ts.prompts)
	}
	if !ts.prompts[0].hasExit || ts.lastCommandExit != 0 || ts.prompts[0].commandLine < 0 {
		t.Fatalf("prompt lifecycle = %+v exit=%d", ts.prompts[0], ts.lastCommandExit)
	}
}

func TestKittyKeyboardExtendedFlags(t *testing.T) {
	ev := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Text: "a"}
	if got, ok := kittyKeySequence(ev, 8, false); !ok || got != "\x1b[97;1u" {
		t.Fatalf("all keys = %q %v", got, ok)
	}
	if got, ok := kittyKeySequence(ev, 16, false); !ok || got != "\x1b[97;1;97u" {
		t.Fatalf("associated text = %q %v", got, ok)
	}
	ev.Mods = ui.Shift
	if got, ok := kittyKeySequence(ev, 4, false); !ok || got != "\x1b[97:65;2u" {
		t.Fatalf("alternate keys = %q %v", got, ok)
	}
}

func TestMouseUTF8AndWin32Scan(t *testing.T) {
	got := string(mouseUTF8(0, 300, 2))
	if got != "\x1b[M"+string(rune(32))+string(rune(333))+string(rune(35)) {
		t.Fatalf("utf8 mouse = %q", got)
	}
	ev := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Code: ui.CodeKeyA}
	if code := win32ScanCode(ev); code != 0x1E {
		t.Fatalf("scan code = %#x", code)
	}
	pkt, ok := win32KeyPacket(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyLeft, Code: ui.CodeArrowLeft})
	if !ok || !strings.Contains(string(pkt), "\x1b[37;75;") {
		t.Fatalf("win32 packet = %q", pkt)
	}
}

func TestWin32ExtendedKeys(t *testing.T) {
	cases := []struct {
		ev   ui.InputEvent
		vk   int
		scan int
	}{
		{ui.InputEvent{Code: ui.CodeContextMenu, Key: ui.KeyContextMenu}, 0x5D, 0x5D},
		{ui.InputEvent{Code: ui.CodeNumpad7}, 0x67, 0x47},
		{ui.InputEvent{Code: ui.CodeNumpadAdd}, 0x6B, 0x4E},
		{ui.InputEvent{Code: ui.CodePrintScreen}, 0x2C, 0x37},
		{ui.InputEvent{Code: ui.CodeAudioVolumeUp}, 0xAF, 0},
		{ui.InputEvent{Code: ui.CodeF13}, 0x7C, 0x64},
	}
	for _, c := range cases {
		if got := win32VirtualKey(c.ev); got != c.vk {
			t.Fatalf("%v vk = %#x want %#x", c.ev.Code, got, c.vk)
		}
		if got := win32ScanCode(c.ev); got != c.scan {
			t.Fatalf("%v scan = %#x want %#x", c.ev.Code, got, c.scan)
		}
	}
}

func TestNotificationActionReport(t *testing.T) {
	ts := &termState{emu: term.NewEmulator(20, 4)}
	var got termNotification
	ts.onNotifyMeta = func(n termNotification) { got = n }
	ts.handleNotify99("i=42:u=1:a=report,focus:p=body;Build done")
	if got.ID != "42" || got.Body != "Build done" || len(got.Actions) != 2 {
		t.Fatalf("notification = %+v", got)
	}
	if got.Actions[0] != "report" || got.Actions[1] != "focus" {
		t.Fatalf("actions = %v", got.Actions)
	}
}

func TestKittyFunctionalKeySequence(t *testing.T) {
	cases := []struct {
		name string
		ev   ui.InputEvent
		want string
	}{
		{"up", ui.InputEvent{Key: ui.KeyUp}, "\x1b[1;1A"},
		{"down", ui.InputEvent{Key: ui.KeyDown}, "\x1b[1;1B"},
		{"left", ui.InputEvent{Key: ui.KeyLeft}, "\x1b[1;1D"},
		{"right", ui.InputEvent{Key: ui.KeyRight}, "\x1b[1;1C"},
		{"home", ui.InputEvent{Key: ui.KeyHome}, "\x1b[1;1H"},
		{"end", ui.InputEvent{Key: ui.KeyEnd}, "\x1b[1;1F"},
		{"insert", ui.InputEvent{Key: ui.KeyInsert}, "\x1b[2;1~"},
		{"delete", ui.InputEvent{Key: ui.KeyDelete}, "\x1b[3;1~"},
		{"pageup", ui.InputEvent{Key: ui.KeyPageUp}, "\x1b[5;1~"},
		{"pagedown", ui.InputEvent{Key: ui.KeyPageDown}, "\x1b[6;1~"},
		{"f1", ui.InputEvent{Key: ui.KeyF1}, "\x1b[1;1P"},
		{"f3", ui.InputEvent{Key: ui.KeyF3}, "\x1b[13;1~"},
		{"f5", ui.InputEvent{Key: ui.KeyF5}, "\x1b[15;1~"},
		{"ctrl-down", ui.InputEvent{Key: ui.KeyDown, Mods: ui.Ctrl}, "\x1b[1;5B"},
	}
	for _, tc := range cases {
		tc.ev.Kind = ui.InputKeyDown
		if got, ok := kittyKeySequence(tc.ev, 5, false); !ok || got != tc.want {
			t.Fatalf("%s = %q %v, want %q", tc.name, got, ok, tc.want)
		}
	}
	down := ui.InputEvent{Kind: ui.InputKeyUp, Key: ui.KeyDown}
	if got, ok := kittyKeySequence(down, 7, true); !ok || got != "\x1b[1;1:3B" {
		t.Fatalf("release down = %q %v", got, ok)
	}
}

func TestClaudeKittyKeyboardCompatibility(t *testing.T) {
	emu := term.NewEmulator(20, 5)
	// Claude Code under a kitty-capable terminal profile enters extended
	// keyboard mode with this exact prefix, then queries ?u.
	emu.WriteString("\x1b[<u\x1b[>5u\x1b[>4;2m")
	if got := emu.KittyFlags(); got != 5 {
		t.Fatalf("kitty flags = %d", got)
	}
	down := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyDown}
	got, ok := kittyKeySequence(down, emu.KittyFlags(), false)
	if !ok || got != "\x1b[1;1B" {
		t.Fatalf("Claude down = %q %v", got, ok)
	}
	emu.WriteString("\x1b[<u")
	if got := emu.KittyFlags(); got != 0 {
		t.Fatalf("kitty pop = %d", got)
	}
}
