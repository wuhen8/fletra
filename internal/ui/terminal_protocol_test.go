package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/wuhen8/fletra/internal/term"
	"github.com/wuhen8/fletra/internal/termproto"
)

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

func TestClaudeKittyKeyboardCompatibility(t *testing.T) {
	emu := term.NewEmulator(20, 5)
	// Claude Code under a kitty-capable terminal profile enters extended
	// keyboard mode with this exact prefix, then queries ?u.
	emu.WriteString("\x1b[<u\x1b[>5u\x1b[>4;2m")
	if got := emu.KittyFlags(); got != 5 {
		t.Fatalf("kitty flags = %d", got)
	}
	down := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyDown}
	got, ok := termproto.KittyKeySequence(termProtoEvent(down), emu.KittyFlags(), false)
	if !ok || got != "\x1b[1;1B" {
		t.Fatalf("Claude down = %q %v", got, ok)
	}
	emu.WriteString("\x1b[<u")
	if got := emu.KittyFlags(); got != 0 {
		t.Fatalf("kitty pop = %d", got)
	}
}

func TestTermProtoEventTranslation(t *testing.T) {
	ev := termProtoEvent(ui.InputEvent{
		Kind: ui.InputKeyDown, Key: ui.KeyA, Code: ui.CodeKeyA,
		Physical: ui.KeyS, Mods: ui.Ctrl | ui.Shift, Repeat: true,
	})
	if ev.Kind != termproto.KindDown || ev.Key != termproto.KeyA || ev.Code != termproto.CodeKeyA ||
		ev.Physical != termproto.KeyS || ev.Repeat != true || ev.Mods != termproto.ModCtrl|termproto.ModShift {
		t.Fatalf("translated event = %+v", ev)
	}
	for _, tc := range []struct {
		in   ui.InputEvent
		kind termproto.Kind
		key  termproto.Key
	}{
		{ui.InputEvent{Kind: ui.InputKeyUp, Key: ui.KeyUp}, termproto.KindUp, termproto.KeyUp},
		{ui.InputEvent{Kind: ui.InputText, Key: ui.Key0}, termproto.KindText, termproto.Key0},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyContextMenu}, termproto.KindDown, termproto.KeyContextMenu},
		{ui.InputEvent{Kind: ui.InputCommand}, termproto.KindOther, termproto.KeyUnknown},
	} {
		got := termProtoEvent(tc.in)
		if got.Kind != tc.kind || got.Key != tc.key {
			t.Fatalf("translated %+v = %+v", tc.in, got)
		}
	}
}
