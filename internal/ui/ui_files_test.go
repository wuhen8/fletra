package ui

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestSFTPClickKeepsTablePlace(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-place", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{
		{Name: "notes.txt", Path: "/notes.txt", Size: 2048},
		{Name: "logs", Path: "/logs", IsDir: true},
		{Name: "deploy.log", Path: "/deploy.log", Size: 512},
	}
	v.fileAt = -1
	v.filesLoading = true // 防止双击真的去连接测试主机

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	before, ok := tt.Find("notes.txt")
	if !ok {
		t.Fatal("notes.txt not shown")
	}
	// 名称列必须从同一左边开始：短名字不能因为整行居中而向右缩。
	nameX := before.X
	for _, name := range []string{"logs", "deploy.log"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%s not shown", name)
		}
		if math.Abs(float64(r.X-nameX)) > 0.5 {
			t.Fatalf("name column is not left aligned: notes.txt at %.1f, %s at %.1f", nameX, name, r.X)
		}
	}
	small, ok := tt.Find("512 B")
	if !ok {
		t.Fatal("512 B not shown")
	}
	large, ok := tt.Find("2.0 KB")
	if !ok {
		t.Fatal("2.0 KB not shown")
	}
	if math.Abs(float64((small.X+small.W)-(large.X+large.W))) > 1 {
		t.Fatalf("size column is not right aligned: 512 B ends at %.1f, 2.0 KB ends at %.1f", small.X+small.W, large.X+large.W)
	}
	pageVer := d.pageVer.Peek()
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("selecting a file row rebuilt the page: version %d -> %d", pageVer, got)
	}
	after, ok := tt.Find("notes.txt")
	if !ok {
		t.Fatal("notes.txt disappeared after selection")
	}
	if math.Abs(float64(after.Y-before.Y)) > 0.5 {
		t.Fatalf("table jumped when selecting a folder: %.1f -> %.1f", before.Y, after.Y)
	}

	// 双击的第二下必须还落在同一行；旧实现因为第一下选中后出现操作栏，
	// 表格上移，第二下会命中上一行（notes.txt），导致永远进不了文件夹。
	r, ok := tt.Find("logs")
	if !ok {
		t.Fatal("logs row not shown")
	}
	tt.ClickCount(r.Center(), 2)
	frameT(d, tt)
	// Activation starts a directory load at once. The old listing is replaced
	// by the loading state, so assert the target rather than a row index that
	// no longer exists.
	if v.filesDir != "/logs" {
		t.Fatalf("double click opened %q, want /logs", v.filesDir)
	}
}

func TestGlobalShortcuts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)

	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	frameT(d, tt)
	if d.screen != screenFlow {
		t.Fatalf("Cmd+Shift+N screen = %v, want flow", d.screen)
	}

	tt.Key(ui.Cmd, ui.KeyN)
	frameT(d, tt)
	if !d.hostModal {
		t.Fatal("Cmd+N did not open the new host dialog")
	}
	d.hostModal = false

	d.openSettings()
	frameT(d, tt)
	d.settings.LogFileName = "shortcut.log"
	tt.Key(ui.Cmd, ui.KeyS)
	frameT(d, tt)
	if d.settingsErr != "" {
		t.Fatalf("Cmd+S settings error: %s", d.settingsErr)
	}
	if got := d.app.Store.Settings().LogFileName; got != "shortcut.log" {
		t.Fatalf("Cmd+S saved log file name = %q", got)
	}
}

func showEditorWindowForTest(d *desk, tabs ...*remoteEditor) *editorWindow {
	w := &editorWindow{Open: true, Tabs: tabs, PosSet: true, Pos: ui.Point{X: 150, Y: 70}, FocusPending: true}
	if len(tabs) > 0 {
		w.Active = 0
	}
	d.editor = w
	return w
}

func TestUIEditorShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	d.status[h.ID] = "connected"
	buf := editor.NewBuffer("#!/usr/bin/env bash\nset -eu\n\nVERSION=\"$(cat VERSION)\"\nTARGET=\"releases/$VERSION\"\n\nmkdir -p \"$TARGET\"\ntar -xzf app.tar.gz -C \"$TARGET\"\n")
	buf.SetLanguage(editor.LanguageForText("deploy.sh", buf.String()))
	conf := editor.NewBuffer("upstream web {\n    server 10.0.0.11:8080;\n}\n")
	conf.SetLanguage(editor.LanguageForText("nginx.conf", conf.String()))
	conf.Set(conf.String() + "# draft\n")
	showEditorWindowForTest(d, &remoteEditor{
		HostID: h.ID,
		Entry:  FileEntry{Name: "deploy.sh", Path: "/home/deploy/releases/deploy.sh", Size: 240},
		State:  &editor.State{Buffer: buf, Label: "deploy.sh", WrapGuides: []int{80, 100}},
	}, &remoteEditor{
		HostID: h.ID,
		Entry:  FileEntry{Name: "nginx.conf", Path: "/etc/nginx/nginx.conf", Size: 512},
		State:  &editor.State{Buffer: conf, Label: "nginx.conf"},
	})
	writeShot(t, "/tmp/ui-editor.png", d.view, 1358, 855)
}

func TestEditorSaveShortcut(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "shortcut-editor", Address: "127.0.0.1", Port: srv.port()})
	remote := filepath.Join(srv.root, "edit.txt")
	if err := os.WriteFile(remote, []byte("old\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	d := &desk{app: app}
	defer app.Close()
	d.reloadHosts()
	showEditorWindowForTest(d, &remoteEditor{
		HostID: host.ID,
		Entry:  FileEntry{Name: "edit.txt", Path: "edit.txt"},
		State:  &editor.State{Buffer: editor.NewBuffer("new from shortcut\n"), Label: "edit.txt"},
	})
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.Key(ui.Cmd, ui.KeyS)
	frameT(d, tt)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(remote)
		if err == nil && string(data) == "new from shortcut\n" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, _ := os.ReadFile(remote)
	t.Fatalf("Cmd+S did not save the editor buffer: %q", data)
}

func TestSFTPNewFilePromptCreatesFile(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{Name: "new-file-ui", Address: "127.0.0.1", Port: srv.port()})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = ""
	v.files = nil

	d.newFile(h, "")
	d.prompt.Value = "ui-created.txt"
	d.runPrompt()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(filepath.Join(srv.root, "ui-created.txt")); err == nil && info.Size() == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("new file prompt did not create the remote file")
}

func TestEditorWindowDragsFromTitleBar(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("package ui\n")
	w := showEditorWindowForTest(d, &remoteEditor{
		Entry: FileEntry{Name: "drag.go", Path: "/srv/drag.go"},
		State: &editor.State{Buffer: buf, Label: "drag.go"},
	})
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if w.Header.W <= 0 {
		t.Fatal("editor title bar was not measured")
	}
	start := w.Pos
	x, y := w.Header.X+4, w.Header.Y+w.Header.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: x + 70, Y: y + 45})
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: x + 90, Y: y + 60})
	frameT(d, tt)
	tt.Release(ui.Point{X: x + 90, Y: y + 60})
	frameT(d, tt)
	if w.Pos.X == start.X && w.Pos.Y == start.Y {
		t.Fatal("dragging the title bar did not move the editor")
	}
	if !w.Open || w.Pos.X < 10 || w.Pos.Y < 10 {
		t.Fatalf("editor moved out of bounds or closed: pos=%v open=%v", w.Pos, w.Open)
	}
}

func TestEditorWindowDragsFromBlankTabStrip(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	b := &remoteEditor{Entry: FileEntry{Name: "b.txt", Path: "/b.txt"}, State: &editor.State{Buffer: editor.NewBuffer("b\n"), Label: "b.txt"}}
	w := showEditorWindowForTest(d, a, b)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if len(w.ChipRects) != 2 {
		t.Fatalf("tab chips were not measured: %+v", w.ChipRects)
	}
	last := w.ChipRects[1]
	x, y := last.X+last.W+30, w.Header.Y+w.Header.H/2
	if x >= w.CloseButton.X {
		x = (last.X + last.W + w.CloseButton.X) / 2
	}
	start := w.Pos
	tt.Press(ui.Point{X: x, Y: y}, 0)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: x + 40, Y: y + 35})
	frameT(d, tt)
	tt.Release(ui.Point{X: x + 40, Y: y + 35})
	frameT(d, tt)
	if w.Pos == start {
		t.Fatalf("blank tab strip did not drag the window: pos=%v start=%v chips=%+v", w.Pos, start, w.ChipRects)
	}
}

func TestEditorWindowDoesNotBlockTheRestOfTheApp(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("notes\n")
	w := showEditorWindowForTest(d, &remoteEditor{
		Entry: FileEntry{Name: "notes.txt", Path: "/notes.txt"},
		State: &editor.State{Buffer: buf, Label: "notes.txt"},
	})
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "设置"); err != nil {
		t.Fatalf("clicking outside the editor was blocked: %v", err)
	}
	frameT(d, tt)
	if d.screen != screenSettings {
		t.Fatalf("click outside the editor did not reach the app: screen=%v", d.screen)
	}
	if !w.Open {
		t.Fatal("clicking outside the editor closed it")
	}
}

func TestEditorTabsSwitchAndCloseIndependently(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	b := &remoteEditor{Entry: FileEntry{Name: "b.txt", Path: "/b.txt"}, State: &editor.State{Buffer: editor.NewBuffer("b\n"), Label: "b.txt"}}
	w := showEditorWindowForTest(d, a, b)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "b.txt"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if w.Active != 1 {
		t.Fatalf("clicking b.txt did not activate its tab: active=%d", w.Active)
	}
	d.closeFileEditor(a)
	if len(w.Tabs) != 1 || w.Tabs[0] != b || w.Active != 0 || !w.Open {
		t.Fatalf("closing an inactive tab disturbed the active one: tabs=%d active=%d open=%v", len(w.Tabs), w.Active, w.Open)
	}
	d.closeFileEditor(b)
	if len(w.Tabs) != 0 || w.Open {
		t.Fatalf("closing the last tab did not close the editor: tabs=%d open=%v", len(w.Tabs), w.Open)
	}
	if !w.PosSet || w.Pos == (ui.Point{}) {
		t.Fatal("closing the last tab discarded the window position")
	}
}

func TestEditorWindowCloseButtonClosesWithoutDrag(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	w := showEditorWindowForTest(d, a)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "关闭编辑器窗口"); err != nil {
		t.Fatalf("close button was covered by the title drag area: %v", err)
	}
	frameT(d, tt)
	if w.Open || len(w.Tabs) != 0 {
		t.Fatalf("clicking close kept the editor: open=%v tabs=%d", w.Open, len(w.Tabs))
	}
}

func TestEditorOpensWithKeyboardFocusAndTypesNewlines(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("hello")
	ed := &remoteEditor{Entry: FileEntry{Name: "typing.txt", Path: "/typing.txt"}, State: &editor.State{Buffer: buf, Label: "typing.txt"}}
	showEditorWindowForTest(d, ed)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !ed.State.Focused() {
		t.Fatal("editor did not take keyboard focus when its window opened")
	}
	tt.Type("abc")
	tt.Frame()
	if got := buf.String(); got != "abchello" {
		t.Fatalf("typed text did not reach the editor: %q", got)
	}
	if !tt.HasText("未保存") {
		t.Fatal("unsaved indicator did not update live after typing")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("next")
	tt.Frame()
	if got := buf.String(); got != "abc\nnexthello" {
		t.Fatalf("Enter or following typing was lost: %q", got)
	}
	frameT(d, tt)
	tt.Type("!")
	tt.Frame()
	if got := buf.String(); got != "abc\nnext!hello" {
		t.Fatalf("typing lost focus after a view rebuild: %q", got)
	}
}

func TestEditorWindowTitleCarriesEditorIdentity(t *testing.T) {
	w := &editorWindow{Tabs: []*remoteEditor{{Entry: FileEntry{Name: "config.yaml"}}}, Active: 0}
	if got, want := editorNativeTitle(w), L("Fletra编辑器")+" - config.yaml"; got != want {
		t.Fatalf("window title = %q, want %q", got, want)
	}
	empty := &editorWindow{}
	if got, want := editorNativeTitle(empty), L("Fletra编辑器"); got != want {
		t.Fatalf("fallback window title = %q, want %q", got, want)
	}
}

func TestEditorTabCloseButtonClickClosesOnlyThatTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	b := &remoteEditor{Entry: FileEntry{Name: "b.txt", Path: "/b.txt"}, State: &editor.State{Buffer: editor.NewBuffer("b\n"), Label: "b.txt"}}
	w := showEditorWindowForTest(d, a, b)
	w.Active = 1
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if len(w.ChipRects) != 2 {
		t.Fatalf("tab chips were not measured: %+v", w.ChipRects)
	}
	chip := w.ChipRects[0]
	tt.ClickAt(ui.Point{X: chip.X + chip.W - 14, Y: chip.Y + chip.H/2})
	frameT(d, tt)
	if len(w.Tabs) != 1 || w.Tabs[0] != b || w.Active != 0 || !w.Open {
		t.Fatalf("clicking a tab's close button did not close that tab: tabs=%d active=%d open=%v", len(w.Tabs), w.Active, w.Open)
	}
}

func TestEditorNativeConfirmRendersInsideEditorWindow(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("x\n")
	buf.Set("changed\n")
	ed := &remoteEditor{Entry: FileEntry{Name: "x.txt", Path: "/x.txt"}, State: &editor.State{Buffer: buf, Label: "x.txt"}}
	w := showEditorWindowForTest(d, ed)
	d.closeEditorWindow()
	if !d.confirm.Open {
		t.Fatal("closing a modified editor did not request confirmation")
	}
	tt := ui.NewTester(d.editorNativeView, 900, 600)
	tt.Frame()
	if !tt.HasText("放弃未保存的修改？") {
		t.Fatalf("confirmation was registered for the main window instead of drawn in the editor window: %v", tt.Texts())
	}
	if err := tt.Click("放弃修改"); err != nil {
		t.Fatalf("confirmation button was not clickable in the editor window: %v", err)
	}
	tt.Frame()
	if w.Open || len(w.Tabs) != 0 || d.confirm.Open {
		t.Fatalf("confirming the close left the editor open: open=%v tabs=%d confirm=%v", w.Open, len(w.Tabs), d.confirm.Open)
	}
}

func TestEditorCancelCloseDialogRestoresKeyboardFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("hello")
	ed := &remoteEditor{Entry: FileEntry{Name: "x.txt", Path: "/x.txt"}, State: &editor.State{Buffer: buf, Label: "x.txt"}}
	showEditorWindowForTest(d, ed)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.Type("A")
	tt.Frame()
	d.closeEditorWindow()
	frameT(d, tt)
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("cancel button not clickable: %v", err)
	}
	frameT(d, tt)
	if d.confirm.Open {
		t.Fatal("cancel left the confirmation open")
	}
	tt.Type("B")
	tt.Frame()
	if got := buf.String(); got != "ABhello" {
		t.Fatalf("typing after cancelling did not reach the editor: %q", got)
	}
}

func TestEditorDirectConfirmEscapeCancelsAndRestoresFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("x\n")
	buf.Set("changed\n")
	ed := &remoteEditor{Entry: FileEntry{Name: "x.txt", Path: "/x.txt"}, State: &editor.State{Buffer: buf, Label: "x.txt"}}
	w := showEditorWindowForTest(d, ed)
	ver := ui.NewSignal(0)
	w.Ver = ver
	view := func() { auxView(ver, d.editorNativeView) }
	d.closeEditorWindow()
	if !d.confirm.Open {
		t.Fatal("closing a modified editor did not request confirmation")
	}
	tt := ui.NewTester(view, 900, 600)
	tt.Frame()
	if !tt.HasText("放弃未保存的修改？") {
		t.Fatalf("direct confirmation did not render: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if d.confirm.Open || d.confirm.Action != nil || !w.Open || len(w.Tabs) != 1 {
		t.Fatalf("Escape left the confirmation active: open=%v action=%v editorOpen=%v tabs=%d", d.confirm.Open, d.confirm.Action != nil, w.Open, len(w.Tabs))
	}
	// The native window bumps its version signal on the focus restore
	// invalidate; mirror that here before the tester frames again.
	ver.Set(ver.Get() + 1)
	tt.Frame()
	if !ed.State.Focused() {
		t.Fatal("Escape did not restore keyboard focus to the editor")
	}
	tt.Type("Z")
	tt.Frame()
	if got := buf.String(); got != "Zchanged\n" {
		t.Fatalf("typing after Escape did not reach the editor: %q", got)
	}
}

func TestEditorCloseActiveLastTabSelectsRemaining(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	b := &remoteEditor{Entry: FileEntry{Name: "b.txt", Path: "/b.txt"}, State: &editor.State{Buffer: editor.NewBuffer("b\n"), Label: "b.txt"}}
	w := showEditorWindowForTest(d, a, b)
	w.Active = 1
	d.closeFileEditor(b)
	if len(w.Tabs) != 1 || w.Tabs[0] != a || w.Active != 0 || !w.Open {
		t.Fatalf("closing the active last tab left active=%d tabs=%d open=%v", w.Active, len(w.Tabs), w.Open)
	}
}

func TestEditorCloseWindowConfirmsModifiedTabsOnce(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := &remoteEditor{Entry: FileEntry{Name: "a.txt", Path: "/a.txt"}, State: &editor.State{Buffer: editor.NewBuffer("a\n"), Label: "a.txt"}}
	b := &remoteEditor{Entry: FileEntry{Name: "b.txt", Path: "/b.txt"}, State: &editor.State{Buffer: editor.NewBuffer("b\n"), Label: "b.txt"}}
	a.State.Buffer.Set("changed a\n")
	b.State.Buffer.Set("changed b\n")
	w := showEditorWindowForTest(d, a, b)
	d.closeEditorWindow()
	if !d.confirm.Open {
		t.Fatal("closing a window with modified files did not confirm")
	}
	if !strings.Contains(d.confirm.Message, "2") {
		t.Fatalf("confirmation did not count both files: %q", d.confirm.Message)
	}
	d.confirm.Action()
	if w.Open || len(w.Tabs) != 0 {
		t.Fatalf("confirmed close kept the window: open=%v tabs=%d", w.Open, len(w.Tabs))
	}
}

func TestSFTPWindowRemembersDirectoryPerHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "panel-a", Address: "10.0.0.1", Port: 22})
	b := saveHost(t, d.app, HostInput{Name: "panel-b", Address: "10.0.0.2", Port: 22})
	d.reloadHosts()

	va := d.prepareSFTPView(a.ID)
	va.filesLoaded = true
	va.filesDir = "/srv/app"
	va.filesHome = "/home/deploy"
	va.filesParent = "/srv"
	va.files = []FileEntry{{Name: "release.log", Path: "/srv/app/release.log"}}
	va.fileAt = 0
	d.openSFTPWindow(mustHost(t, d, a.ID))

	vb := d.prepareSFTPView(b.ID)
	if vb.filesLoaded || vb.filesDir != "" || len(vb.files) != 0 || vb.filesSession == va.filesSession {
		t.Fatalf("host B inherited host A state: %+v", vb)
	}
	vb.filesLoaded = true
	vb.filesDir = "/opt/b"
	vb.files = []FileEntry{{Name: "b.txt", Path: "/opt/b/b.txt"}}
	d.openSFTPWindow(mustHost(t, d, b.ID))

	if va.filesDir != "/srv/app" || !va.filesLoaded || len(va.files) != 1 || va.fileAt != 0 {
		t.Fatalf("host A view changed after opening host B: %+v", va)
	}
	if !d.sftpWindowOpen(a.ID) || !d.sftpWindowOpen(b.ID) {
		t.Fatal("opening host B closed host A's SFTP window")
	}
	// Raising an already loaded window keeps its directory and listing.
	d.openSFTPWindow(mustHost(t, d, a.ID))
	if va.filesDir != "/srv/app" || !va.filesLoaded || len(va.files) != 1 {
		t.Fatalf("reopening host A reset its directory: %+v", va)
	}
}
func TestSFTPWindowKeepsConnectionUntilTabCloses(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{Name: "panel-conn", Address: "127.0.0.1", Port: srv.port()})
	d.reloadHosts()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connKey := sessionConnKey(h.ID, h.ID)
	if _, err := d.app.Hub.SFTPKey(ctx, h.ID, connKey); err != nil {
		t.Fatal(err)
	}
	before := d.app.Hub.StatusKey(h.ID, connKey)
	if !before.Connected {
		t.Fatal("SFTP connection was not established")
	}
	d.screen = screenHost
	d.current = h.ID
	d.ensureHostTab(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesSession = h.ID
	v.filesKey = connKey
	v.filesLoaded = true
	v.filesDir = "/srv/keep"
	v.filesHome = "/srv"
	v.files = []FileEntry{{Name: "keep.txt", Path: "/srv/keep.txt"}}
	d.openSFTPWindow(h)
	after := d.app.Hub.StatusKey(h.ID, connKey)
	if !after.Connected || !after.Since.Equal(before.Since) {
		t.Fatalf("opening the SFTP window reconnected SFTP: before=%v after=%v", before, after)
	}
	if v.filesDir != "/srv/keep" || !v.filesLoaded {
		t.Fatalf("reopen changed the directory: %q loaded=%v", v.filesDir, v.filesLoaded)
	}

	tab := workTab{ID: "host:" + h.ID, Kind: "host", HostID: h.ID}
	d.closeTabsNow([]workTab{tab})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && d.app.Hub.StatusKey(h.ID, connKey).Connected {
		time.Sleep(10 * time.Millisecond)
	}
	if st := d.app.Hub.StatusKey(h.ID, connKey); st.Connected {
		t.Fatal("closing the terminal tab did not disconnect the host")
	}
	if d.sftpViewIf(h.ID) != nil || d.sftpWindowOpen(h.ID) {
		t.Fatal("closing the terminal tab kept the host's SFTP window")
	}
}
func TestDirectoryCacheScopedToHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	out := Directory{Path: "/srv/logs", Home: "/home/me", Parent: "/srv", Entries: []FileEntry{{Name: "a.txt", Path: "/srv/logs/a.txt"}}}
	d.rememberDirectory("host-a", "/srv/logs", out)
	if got, ok := d.cachedDirectory("host-a", "/srv/logs"); !ok || got.Path != "/srv/logs" {
		t.Fatalf("cache miss for same host: %+v, %v", got, ok)
	}
	if got, ok := d.cachedDirectory("host-b", "/srv/logs"); ok {
		t.Fatalf("cache leaked across hosts: %+v", got)
	}
	d.invalidateDirectoryCache("host-a")
	if _, ok := d.cachedDirectory("host-a", "/srv/logs"); ok {
		t.Fatal("cache was not invalidated")
	}
}

func TestDroppedDownloadQueuesFilesAndFolders(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "drop", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.transferHold = true // keep the queue from starting a network transfer
	d.queueDroppedDownload(hostSummaryOr(d, h.ID), []FileEntry{
		{Name: "notes.txt", Path: "/notes.txt"},
		{Name: "logs", Path: "/srv/logs", IsDir: true},
	}, "/tmp/drop-dest")
	if len(d.transfers) != 2 {
		t.Fatalf("queued %d transfers, want 2", len(d.transfers))
	}
	if got := d.transfers[0].LocalPath; got != filepath.Join("/tmp/drop-dest", "notes.txt") {
		t.Fatalf("file local path = %q", got)
	}
	if got := d.transfers[1].Kind; got != transferFolder {
		t.Fatalf("folder kind = %q", got)
	}
	if got := d.transfers[1].LocalPath; got != filepath.Join("/tmp/drop-dest", "logs.zip") {
		t.Fatalf("folder local path = %q", got)
	}
}

// TestSFTPDoubleClickActivatesDir guards the native double-click path: a
// plain selection click leaves the table mounted, so MyGo keeps its click
// count and OnActivate fires on the second click.
func TestSFTPDoubleClickActivatesDir(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-activate", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesLoading = false
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{{Name: "logs", Path: "/logs", IsDir: true}}
	v.fileAt = -1

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if v.fileAt != 0 {
		t.Fatalf("first click selected row %d, want 0", v.fileAt)
	}
	r, ok := tt.Find("logs")
	if !ok {
		t.Fatal("logs row not shown")
	}
	tt.ClickCount(r.Center(), 2)
	frameT(d, tt)
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return v.filesErr != ""
	})
}

// TestTableRowDragExportsValue guards the SFTP download shelf: DragRows was
// configured on the file table but the compatibility table never attached a
// drag source, so dragging a row towards the shelf did nothing.
func TestTableRowDragExportsValue(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	got := ui.NewSignal(-1)
	items := []int{0, 1, 2}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Box().Style(s.Height(150)).Children(func() {
				table := ui.Table(items, func(i int) int { return i },
					[]ui.TableColumn{{Title: "名称", Fixed: true}},
					func(i, _ int) { ui.Text(fmt.Sprintf("drag-row-%d", i)) })
				table.RowHeight(36).DragRows(func(rows []int) any {
					if len(rows) == 1 {
						return rows[0]
					}
					return nil
				})
				table.Style(s.Height(150))
			})
			ui.Text("drag-target").Style(s.Height(50)).OnDrop(func(v int, at ui.Point) { got.Set(v) })
		})
	}, 600, 260)
	tt.Frame()
	row, ok := tt.Find("drag-row-1")
	if !ok {
		t.Fatal("drag-row-1 not shown")
	}
	target, ok := tt.Find("drag-target")
	if !ok {
		t.Fatal("drag-target not shown")
	}
	tt.Drag(ui.Point{X: row.X + 2, Y: row.Y + 2}, ui.Point{X: target.X + 2, Y: target.Y + 2})
	if got.Get() != 1 {
		t.Fatalf("drag exported row %d, want 1", got.Get())
	}
}

func TestRemoteEntryNameRejectsTraversal(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../outside", "dir/file", `dir\file`, "nul\x00byte"} {
		if validRemoteEntryName(name) {
			t.Fatalf("validRemoteEntryName(%q) = true, want false", name)
		}
	}
	for _, name := range []string{"file.txt", "..hidden", "a..b", "发布 包.tar.gz", "用户目录"} {
		if !validRemoteEntryName(name) {
			t.Fatalf("validRemoteEntryName(%q) = false, want true", name)
		}
	}
}

func TestSFTPPromptButtonsClick(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prompt-click", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.prompt = promptState{Open: true, Title: "新建文件夹", Label: "文件夹名称", Value: "old"}
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "取消"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.prompt.Open {
		t.Fatal("取消 did not close the prompt")
	}
	if _, ok := tt.Find("取消"); ok {
		t.Fatal("取消 closed the flag but left the dialog on screen")
	}
	d.prompt = promptState{Open: true, Title: "新建文件夹", Label: "文件夹名称", Value: "new"}
	got := ""
	d.prompt.Action = func(name string) { got = name }
	frameT(d, tt)
	if err := clickT(d, tt, "确定"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.prompt.Open || got != "new" {
		t.Fatalf("确定 open=%v value=%q, want closed and %q", d.prompt.Open, got, "new")
	}
	if _, ok := tt.Find("取消"); ok {
		t.Fatal("确定 closed the flag but left the dialog on screen")
	}
}

func TestLocalDownloadNameStaysInsideDestination(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../../evil.sh", "/etc/passwd", `..\..\evil.exe`, `C:\Windows\evil.dll`} {
		if got := localDownloadName(name); got != "" && (strings.Contains(got, "/") || got == ".." || got == ".") {
			t.Fatalf("localDownloadName(%q) = %q, want a plain file name", name, got)
		}
	}
	if got := localDownloadName("发布包.tar.gz"); got != "发布包.tar.gz" {
		t.Fatalf("localDownloadName kept %q, want the original name", got)
	}
}

func TestSFTPPathDraftDoesNotChangeTarget(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "path-draft", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesLoading = true // keep the window from starting a real listing
	v.filesDir = "/srv/app"
	v.filesPath = ""
	v.fileAt = -1

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if _, ok := tt.Find("远程目录"); !ok {
		t.Fatal("remote path field not shown")
	}
	if err := tt.Click("远程目录"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/tmp/not-submitted")
	if v.filesDir != "/srv/app" {
		t.Fatalf("typing in the path box changed the upload target to %q", v.filesDir)
	}
	if v.filesPath != "/tmp/not-submitted" {
		t.Fatalf("path draft = %q, want typed text", v.filesPath)
	}
}

func TestSFTPHeaderAlignsWithScrolledRows(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "header-align", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesPath = "/"
	v.files = make([]FileEntry, 0, 40)
	for i := 0; i < 40; i++ {
		v.files = append(v.files, FileEntry{Name: fmt.Sprintf("file-%02d.log", i), Path: fmt.Sprintf("/file-%02d.log", i), Size: int64(512 + i*1024)})
	}
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	head, ok := tt.Find("大小")
	if !ok {
		t.Fatal("size header not shown")
	}
	row, ok := tt.Find("512 B")
	if !ok {
		t.Fatal("size cell not shown")
	}
	// Native Table finds the labeled header cell, whose box includes the
	// 10 DIP right padding of the cell; the row label is the inner text.
	headTextEnd := head.X + head.W - 10
	if math.Abs(float64(headTextEnd-(row.X+row.W))) > 1 {
		t.Fatalf("size header ends at %.1f, row at %.1f: columns misalign when the scrollbar shows", headTextEnd, row.X+row.W)
	}
}

// TestSFTPPathDraftSurvivesListing keeps a half-typed path while a listing
// started earlier returns. Background completions used to overwrite the field
// with the loaded directory, stealing the user's cursor and text.
func TestSFTPPathDraftSurvivesListing(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "path-race", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	v := d.prepareSFTPView(h.ID)
	v.filesDir = "/srv/app"
	v.filesPath = "/tmp/typing"
	v.filesLoaded = true

	d.applyDirectory(v, Directory{Path: "/srv/next", Home: "/home/mc", Parent: "/srv"})
	if v.filesPath != "/tmp/typing" {
		t.Fatalf("listing overwrote path draft with %q", v.filesPath)
	}
	v.filesPath = "/srv/next"
	d.applyDirectory(v, Directory{Path: "/srv/final", Home: "/home/mc", Parent: "/srv"})
	if v.filesPath != "/srv/final" {
		t.Fatalf("path did not follow the loaded directory: %q", v.filesPath)
	}
}

// TestSFTPNarrowPanelDropsModifiedColumn keeps the name column usable at the
// drawer's minimum width: the 修改 column used to squeeze names to a few DIPs.
// TestSFTPWindowShowsAllColumns verifies the independent SFTP window is wide
// enough for name, size and modified columns at the default size.
func TestSFTPWindowShowsAllColumns(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "window-columns", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{{Name: "deploy.log", Path: "/deploy.log", Size: 1024}}

	tt := ui.NewTester(d.rootView, 980, 720)
	frameT(d, tt)
	if !tt.HasText("修改") || !tt.HasText("大小") || !tt.HasText("deploy.log") {
		t.Fatalf("SFTP window columns missing: %v", tt.Texts())
	}
}

// TestSFTPFileListKeepsScrollPosition verifies the table's ScrollState is
// bound across rebuilds: the list must stay where the user scrolled instead of
// snapping back to the first row.
func TestSFTPFileListKeepsScrollPosition(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "scroll-files", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesHome = "/"
	for i := 0; i < 60; i++ {
		v.files = append(v.files, FileEntry{Name: fmt.Sprintf("file-%02d.log", i), Path: fmt.Sprintf("/file-%02d.log", i)})
	}
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	st := d.scrollState("files:" + h.ID)
	st.ScrollTo(0, math.MaxFloat32)
	frameT(d, tt)
	if st.Y() <= 0 {
		t.Fatalf("file list did not scroll: Y=%.1f max=%.1f", st.Y(), st.MaxY())
	}
	before := st.Y()
	frameT(d, tt)
	if math.Abs(float64(st.Y()-before)) > 1 {
		t.Fatalf("file list snapped back after rebuild: %.1f -> %.1f", before, st.Y())
	}
}

// TestDownloadCapturesSFTPConnection keeps a queued download on the session
// that opened the save dialog. An empty ConnKey made the transfer open another
// SSH connection (or fail on a temporary host) instead of reusing SFTP.
func TestDownloadCapturesSFTPConnection(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "download-session", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.transferHold = true
	d.enqueueDownloadAt(h, "app.tar", "/app.tar", "/tmp/app.tar", false, "host:s0", "key:s0")
	if len(d.transfers) != 1 {
		t.Fatalf("queued %d transfers, want 1", len(d.transfers))
	}
	task := d.transfers[0]
	if task.Session != "host:s0" || task.ConnKey != "key:s0" {
		t.Fatalf("download bound to session=%q key=%q, want the dialog's s0", task.Session, task.ConnKey)
	}
}

// TestSFTPPathInputAllowsNormalEditing: the remote path is a regular text
// field. Clicking it must not select the whole path, while drag/text
// selection and mid-path edits must survive the post-input rebuild.
func TestSFTPPathInputAllowsNormalEditing(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "path-edit", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesLoading = true
	v.filesDir = "/srv/app"
	v.filesPath = "/srv/app"
	v.files = []FileEntry{{Name: "app.log", Path: "/srv/app/app.log"}}

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("远程目录"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.Focused("远程目录") {
		t.Fatal("clicking the remote path did not focus it")
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyRight) // after the leading slash
	for range 3 {          // select "srv"
		tt.Key(ui.Shift, ui.KeyRight)
	}
	frameT(d, tt)
	if !tt.Focused("远程目录") {
		t.Fatal("path field lost focus after rebuilding")
	}
	tt.Type("opt")
	frameT(d, tt)
	if v.filesPath != "/opt/app" {
		t.Fatalf("replacing a selected path fragment gave %q, want /opt/app", v.filesPath)
	}

	tt.Key(0, ui.KeyEnd)
	frameT(d, tt)
	tt.Type("/logs")
	frameT(d, tt)
	if v.filesPath != "/opt/app/logs" {
		t.Fatalf("appending to the path gave %q, want /opt/app/logs", v.filesPath)
	}
}
