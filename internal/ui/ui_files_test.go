package ui

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestSFTPClickKeepsTablePlace(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-place", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.sidePanel = sidePanelFiles
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesLoaded = true
	d.filesDir = "/"
	d.filesHome = "/"
	d.files = []FileEntry{
		{Name: "notes.txt", Path: "/notes.txt", Size: 2048},
		{Name: "logs", Path: "/logs", IsDir: true},
		{Name: "deploy.log", Path: "/deploy.log", Size: 512},
	}
	d.fileAt = -1
	d.filesLoading = true // 防止双击真的去连接测试主机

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
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	after, ok := tt.Find("notes.txt")
	if !ok {
		t.Fatal("notes.txt disappeared after selection")
	}
	if math.Abs(float64(after.Y-before.Y)) > 0.5 {
		t.Fatalf("table jumped when selecting a folder: %.1f -> %.1f", before.Y, after.Y)
	}

	// 双击的第二下必须还落在同一行；旧实现因为第一下选中后出现操作栏，
	// 表格上移，第二下会命中上一行（notes.txt），导致永远进不了文件夹。
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.fileAt != 1 {
		t.Fatalf("double click selected row %d, want logs row 1", d.fileAt)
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
	d.sidePanel = sidePanelFiles
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesLoaded = true
	d.filesDir = ""
	d.files = nil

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
	x, y := w.Header.X+55, w.Header.Y+w.Header.H/2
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

func TestSFTPPanelRemembersDirectoryPerHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "panel-a", Address: "10.0.0.1", Port: 22})
	b := saveHost(t, d.app, HostInput{Name: "panel-b", Address: "10.0.0.2", Port: 22})
	d.reloadHosts()

	d.filesHost = a.ID
	d.filesLoaded = true
	d.filesDir = "/srv/app"
	d.filesHome = "/home/deploy"
	d.filesParent = "/srv"
	d.files = []FileEntry{{Name: "release.log", Path: "/srv/app/release.log"}}
	d.fileAt = 0

	d.resetFilePanelForHost(b.ID)
	if d.filesHost != b.ID || d.filesLoaded || d.filesDir != "" || len(d.files) != 0 {
		t.Fatalf("host B inherited host A panel: host=%q loaded=%v dir=%q files=%d", d.filesHost, d.filesLoaded, d.filesDir, len(d.files))
	}
	d.resetFilePanelForHost(a.ID)
	if !d.filesLoaded || d.filesDir != "/srv/app" || d.filesHome != "/home/deploy" || len(d.files) != 1 {
		t.Fatalf("host A panel not restored: loaded=%v dir=%q home=%q files=%d", d.filesLoaded, d.filesDir, d.filesHome, len(d.files))
	}

	// Collapsing the drawer only hides it; the directory and list stay put.
	d.sidePanel = sidePanelFiles
	d.sidePanel = ""
	if d.filesDir != "/srv/app" || !d.filesLoaded || d.filesHost != a.ID {
		t.Fatalf("collapse changed the file panel: dir=%q loaded=%v host=%q", d.filesDir, d.filesLoaded, d.filesHost)
	}
	d.sidePanel = sidePanelFiles
	if d.filesDir != "/srv/app" || !d.filesLoaded {
		t.Fatalf("reopen reset the directory: dir=%q loaded=%v", d.filesDir, d.filesLoaded)
	}
}

func TestSFTPPanelCollapseKeepsConnectionUntilTabCloses(t *testing.T) {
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
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesKey = connKey
	d.filesLoaded = true
	d.filesDir = "/srv/keep"
	d.filesHome = "/srv"
	d.files = []FileEntry{{Name: "keep.txt", Path: "/srv/keep.txt"}}
	d.sidePanel = sidePanelFiles

	d.sidePanel = ""
	d.sidePanel = sidePanelFiles
	after := d.app.Hub.StatusKey(h.ID, connKey)
	if !after.Connected || !after.Since.Equal(before.Since) {
		t.Fatalf("SFTP reconnect after collapse: before=%v after=%v", before, after)
	}
	if d.filesDir != "/srv/keep" || !d.filesLoaded {
		t.Fatalf("collapse reopened at the wrong directory: %q loaded=%v", d.filesDir, d.filesLoaded)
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
	if _, ok := d.filePanels[h.ID]; ok {
		t.Fatal("closing the terminal tab kept the SFTP panel snapshot")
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

// TestSFTPDoubleClickActivatesDir guards the double-click path after the
// MyGo 1.0 migration: the view is built again after the first click, so the
// platform's click count restarts and the old ev.Clicks >= 2 check never ran.
func TestSFTPDoubleClickActivatesDir(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-activate", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.sidePanel = sidePanelFiles
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesLoaded = true
	d.filesLoading = false
	d.filesDir = "/"
	d.filesHome = "/"
	d.files = []FileEntry{{Name: "logs", Path: "/logs", IsDir: true}}
	d.fileAt = -1

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.fileAt != 0 {
		t.Fatalf("first click selected row %d, want 0", d.fileAt)
	}
	if err := clickT(d, tt, "logs"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return d.filesErr != ""
	})
}
