package ui

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestTabsAndGroupSelection(t *testing.T) {
	d := newTestDesk(t)
	defer d.closeAllLocalTerminals()
	for _, in := range []HostInput{
		{Name: "prod-a", Address: "127.0.0.1", Port: 22, Username: "root", Group: "生产", AuthMode: AuthAuto},
		{Name: "prod-b", Address: "127.0.0.1", Port: 22, Username: "root", Group: "生产", AuthMode: AuthAuto},
		{Name: "dev", Address: "127.0.0.1", Port: 22, Username: "root", Group: "开发", AuthMode: AuthAuto},
	} {
		_host := in
		_host.Port = 22
		if _, err := NewHosts(d.app).Save(_host); err != nil {
			t.Fatal(err)
		}
	}
	d.reloadHosts()
	if n := d.selectGroup("生产"); n != 2 {
		t.Fatalf("group selection got %d, want 2", n)
	}
	if len(d.selectedIDs()) != 2 {
		t.Fatalf("selected ids: %v", d.selectedIDs())
	}
	d.ensureHostTab(d.selectedIDs()[0])
	d.ensureLocalTab("local:9", "本地终端")
	if len(d.tabs) != 2 {
		t.Fatalf("tabs: %+v", d.tabs)
	}
	d.openLocalTerminal()
	if d.screen != screenLocal || len(d.tabs) != 3 {
		t.Fatalf("screen = %s tabs=%+v", d.screen, d.tabs)
	}
	if d.currentLocal != d.tabs[2].ID {
		t.Fatalf("current local = %q tabs=%+v", d.currentLocal, d.tabs)
	}
}

func TestGroupRowClickCollapsesGroup(t *testing.T) {
	d := newTestDesk(t)
	if err := d.app.Store.AddGroup("生产"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		Name: "prod-a", Address: "127.0.0.1", Port: 22, Username: "root", Group: "生产", AuthMode: AuthAuto,
	}); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	if err := clickT(d, tt, "生产"); err != nil {
		t.Fatal(err)
	}
	if d.groupExpanded("生产") {
		t.Fatalf("group row click did not collapse the group")
	}
	if d.hostSelection().Len() != 0 {
		t.Fatalf("group row click changed selection: %d", d.hostSelection().Len())
	}
}

func TestLocalPlusCreatesIndependentTerminals(t *testing.T) {
	d := newTestDesk(t)
	// Windowless shell output arrives through d.update under d.uiMu; a test
	// acting on the desk directly plays the UI thread and takes the same lock.
	uiDo := func(fn func()) {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		fn()
	}
	uiDo(func() {
		d.openLocalTerminal()
		d.openLocalTerminal()
	})
	uiDo(func() {
		if len(d.locals) != 2 || len(d.tabs) != 2 {
			t.Fatalf("locals=%d tabs=%+v", len(d.locals), d.tabs)
		}
		if d.tabs[0].ID == d.tabs[1].ID || d.tabs[0].Title == d.tabs[1].Title {
			t.Fatalf("tabs are not independent: %+v", d.tabs)
		}
		if d.currentLocal != d.tabs[1].ID {
			t.Fatalf("current=%q want %q", d.currentLocal, d.tabs[1].ID)
		}
		d.focusLocalSession(d.tabs[0].ID)
		if d.currentLocal != d.tabs[0].ID || d.screen != screenLocal {
			t.Fatalf("focus failed: screen=%s current=%q", d.screen, d.currentLocal)
		}
	})
	d.closeAllLocalTerminals()
}

func TestGroupTreeNestsHosts(t *testing.T) {
	d := newTestDesk(t)
	if err := d.app.Store.AddGroup("生产"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		Name: "prod-a", Address: "127.0.0.1", Port: 22, Group: "生产",
	}); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	rows := d.sideRows()
	if len(rows) != 4 || rows[0].group != "" || rows[1].group != "ssh_config" || rows[2].group != "生产" || rows[3].host == nil {
		t.Fatalf("rows = %+v", rows)
	}
	d.toggleGroup("生产")
	if rows := d.sideRows(); len(rows) != 3 {
		t.Fatalf("collapsed rows = %+v", rows)
	}
}

func TestDeleteHostsClearsTabsAndSelection(t *testing.T) {
	d := newTestDesk(t)
	ids := make([]string, 0, 3)
	for _, name := range []string{"prod-a", "prod-b", "dev"} {
		h, err := NewHosts(d.app).Save(HostInput{Name: name, Address: "127.0.0.1", Port: 22, Group: "生产", AuthMode: AuthAuto})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, h.ID)
	}
	d.reloadHosts()
	for _, id := range ids[:2] {
		d.hostSelection().Add(id)
		d.ensureHostTab(id)
	}
	d.screen = screenHost
	d.current = ids[0]
	if err := d.deleteHostsNow(ids[:2]); err != nil {
		t.Fatal(err)
	}
	if len(d.hosts) != 1 || d.hostSelection().Len() != 0 {
		t.Fatalf("hosts=%d selected=%d", len(d.hosts), d.hostSelection().Len())
	}
	if len(d.tabs) != 0 {
		t.Fatalf("tabs not cleaned: %+v", d.tabs)
	}
	if d.screen != screenLocal {
		t.Fatalf("screen = %s, want overview", d.screen)
	}
}

func TestHostContextMenuDeletesSelection(t *testing.T) {
	d := newTestDesk(t)
	ids := make([]string, 0, 2)
	for _, name := range []string{"prod-a", "prod-b"} {
		h, err := NewHosts(d.app).Save(HostInput{Name: name, Address: "127.0.0.1", Port: 22})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, h.ID)
	}
	d.reloadHosts()
	for _, id := range ids {
		d.hostSelection().Add(id)
	}
	tt := ui.NewTester(d.rootView, 1200, 820)
	if err := tt.RightClick("prod-a"); err != nil {
		t.Fatal(err)
	}
	if !menuHas(tt.Menu(), "删除") {
		t.Fatalf("batch delete menu missing: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatal(err)
	}
	if !d.confirm.Open || d.confirm.Title != "删除选中的 2 台主机？" {
		t.Fatalf("confirm = %+v", d.confirm)
	}
	d.confirm.Open = false
	d.confirm.Action = nil
}

type recordingTermWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *recordingTermWriter) Write(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(b)
	return nil
}

func (w *recordingTermWriter) Resize(cols, rows int) error { return nil }

func (w *recordingTermWriter) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestSyncTerminalInputOnlyInTiles(t *testing.T) {
	d := newTestDesk(t)
	d.ensureHostTab("a")
	d.ensureHostTab("b")
	ls := seedLocalSession(t, d)
	localWriter := &recordingTermWriter{}
	ls.Term.shell = localWriter
	d.termViewMode = "tiles"
	d.openTermsView()
	ts1, ts2 := d.termFor("a"), d.termFor("b")
	w1, w2 := &recordingTermWriter{}, &recordingTermWriter{}
	ts1.shell, ts2.shell = w1, w2
	d.settings.SyncTerminalInput = true
	d.writeTerm(ts1, []byte("ls\r"))
	if w1.text() != "ls\r" || w2.text() != "ls\r" || localWriter.text() != "ls\r" {
		t.Fatalf("tiled sync input: a=%q b=%q local=%q", w1.text(), w2.text(), localWriter.text())
	}

	// In tab view the same setting must not broadcast to any other tab.
	d.termViewMode = "tabs"
	d.showHostTerminal("a")
	d.writeTerm(ts1, []byte("pwd\r"))
	d.writeTerm(ls.Term, []byte("whoami\r"))
	if w1.text() != "ls\rpwd\r" || w2.text() != "ls\r" || localWriter.text() != "ls\rwhoami\r" {
		t.Fatalf("tabs must stay independent: a=%q b=%q local=%q", w1.text(), w2.text(), localWriter.text())
	}
}

func TestTileButtonUsesTiledViewMode(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a, err := NewHosts(d.app).Save(HostInput{Name: "tile-a", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "tile-b", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.ensureHostTab(a.ID)
	d.ensureHostTab(b.ID)
	w1, w2 := &recordingTermWriter{}, &recordingTermWriter{}
	d.termFor(a.ID).shell = w1
	d.termFor(b.ID).shell = w2
	d.openHost(a.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if err := clickT(d, tt, "分屏"); err != nil {
		t.Fatalf("tile button missing: %v", err)
	}
	if d.termViewMode != "tiles" || d.app.Store.Settings().TerminalView != "tiles" || d.screen != screenTerms {
		t.Fatalf("tile button did not enter the tiled view: mode=%q stored=%q screen=%q", d.termViewMode, d.app.Store.Settings().TerminalView, d.screen)
	}
	frameT(d, tt)
	tt.RightClickAt(ui.Point{X: 700, Y: 450})
	if !tt.HasText("同步输入") {
		t.Fatalf("sync option missing after tile button: %v", tt.Texts())
	}
	if err := tt.Click("同步输入"); err != nil {
		t.Fatal(err)
	}
	if !d.settings.SyncTerminalInput {
		t.Fatal("sync input was not enabled from the tiled menu")
	}
	d.writeTerm(d.termFor(a.ID), []byte("ls\r"))
	if w1.text() != "ls\r" || w2.text() != "ls\r" {
		t.Fatalf("tile button input did not sync: a=%q b=%q", w1.text(), w2.text())
	}
	if err := clickT(d, tt, "退出分屏"); err != nil {
		t.Fatal(err)
	}
	if d.termViewMode != "tabs" || d.app.Store.Settings().TerminalView != "tabs" || d.screen != screenHost {
		t.Fatalf("exit tile did not restore tabs: mode=%q stored=%q screen=%q", d.termViewMode, d.app.Store.Settings().TerminalView, d.screen)
	}
}

func TestTerminalInputReturnsToLiveScreen(t *testing.T) {
	d := newTestDesk(t)
	ts := d.termFor("a")
	w := &recordingTermWriter{}
	ts.shell = w
	ts.emu.WriteString("one\r\ntwo\r\n")
	ts.scroll = 3
	ts.lastHistory = 5
	d.writeTerm(ts, []byte("pwd\r"))
	if ts.scroll != 0 {
		t.Fatalf("typing kept scrollback offset %d", ts.scroll)
	}
	if ts.lastHistory != ts.emu.ScrollbackLen() {
		t.Fatalf("history snapshot = %d, want %d", ts.lastHistory, ts.emu.ScrollbackLen())
	}
	if w.text() != "pwd\r" {
		t.Fatalf("writer got %q", w.text())
	}
}

func TestSendCommandToAllTargets(t *testing.T) {
	d := newTestDesk(t)
	d.ensureHostTab("a")
	d.ensureHostTab("b")
	ts1, ts2 := d.termFor("a"), d.termFor("b")
	w1, w2 := &recordingTermWriter{}, &recordingTermWriter{}
	ts1.shell, ts2.shell = w1, w2
	d.commandTarget = "all"
	d.sendCommandLine("uptime", "a")
	if w1.text() != "uptime\r" || w2.text() != "uptime\r" {
		t.Fatalf("command all: a=%q b=%q", w1.text(), w2.text())
	}
	if d.commandText != "" {
		t.Fatalf("command input not cleared: %q", d.commandText)
	}
}

func TestTilesViewOnlyOpensExplicitly(t *testing.T) {
	d := newTestDesk(t)
	d.termViewMode = "tiles"
	d.ensureHostTab("a")
	d.ensureHostTab("b")
	d.screen = screenHost
	d.showHostTerminal("b")
	if d.screen != screenHost || d.current != "b" {
		t.Fatalf("new connection must stay on host page: screen=%s current=%s", d.screen, d.current)
	}
	d.openTermsView()
	if d.screen != screenTerms {
		t.Fatalf("explicit tile view did not open: %s", d.screen)
	}
}

func TestCommandBlockPersists(t *testing.T) {
	d := newTestDesk(t)
	d.settings.CommandBlocks = append(d.settings.CommandBlocks, CommandBlock{ID: "cmd_test", Name: "磁盘", Command: "df -h"})
	if !d.saveSettings(true) {
		t.Fatalf("save settings: %s", d.settingsErr)
	}
	got := d.app.Store.Settings().CommandBlocks
	if len(got) != 1 || got[0].Command != "df -h" || got[0].Name != "磁盘" {
		t.Fatalf("command blocks = %+v", got)
	}
}

func TestTerminalOptionsContextMenu(t *testing.T) {
	d := newTestDesk(t)
	h, err := NewHosts(d.app).Save(HostInput{Name: "term", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.termFor(h.ID).shell = &recordingTermWriter{}
	d.termFor(h.ID).emu.Write([]byte("ready\n"))
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	tt.RightClickAt(ui.Point{X: 700, Y: 450})
	if !tt.HasText("平铺视图") {
		t.Fatalf("terminal context menu missing view option: %v", tt.Texts())
	}
	if tt.HasText("同步输入") {
		t.Fatalf("sync input must not appear in tab view: %v", tt.Texts())
	}
	for _, want := range []string{"粘贴", "复制全部", "清屏"} {
		if !tt.HasText(want) {
			t.Fatalf("terminal menu missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("命令发送到激活窗口") || tt.HasText("新建代码块…") {
		t.Fatalf("command-bar options leaked into terminal menu: %v", tt.Texts())
	}
	d.ensureHostTab("b")
	frameT(d, tt)
	if d.screen != screenHost {
		t.Fatalf("second tab changed screen early: %s", d.screen)
	}
	tt.RightClickAt(ui.Point{X: 700, Y: 450})
	if !tt.HasText("平铺视图") {
		t.Fatalf("terminal context menu did not reopen: %v", tt.Texts())
	}
	if err := tt.Click("平铺视图"); err != nil {
		t.Fatal(err)
	}
	if d.termViewMode != "tiles" || d.app.Store.Settings().TerminalView != "tiles" || d.screen != screenTerms {
		t.Fatalf("view not applied: mode=%q stored=%q screen=%q", d.termViewMode, d.app.Store.Settings().TerminalView, d.screen)
	}
	frameT(d, tt)
	termRect, ok := tt.Find("主机终端 term")
	if !ok {
		t.Fatalf("active tiled terminal missing: %v", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: termRect.X + termRect.W/2, Y: termRect.Y + termRect.H/2})
	if !tt.HasText("同步输入") {
		t.Fatalf("sync option missing from tiled menu: %v", tt.Texts())
	}
	if err := tt.Click("同步输入"); err != nil {
		t.Fatal(err)
	}
	if !d.settings.SyncTerminalInput || !d.app.Store.Settings().SyncTerminalInput {
		t.Fatal("sync input not enabled from menu")
	}
	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	rect, ok := tt.Find("命令输入框")
	if !ok {
		t.Fatalf("command input not found: %q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	if len(tt.Menu()) == 0 {
		t.Fatalf("command input context menu missing: %v", tt.Texts())
	}
	if menuHas(tt.Menu(), "平铺视图") || menuHas(tt.Menu(), "同步输入") {
		t.Fatalf("terminal options leaked into command menu: %v", tt.Menu())
	}
	if !menuHas(tt.Menu(), "Copy") && !menuHas(tt.Menu(), "复制") {
		t.Fatalf("text editing actions missing from command menu: %v", tt.Menu())
	}
	if !menuHas(tt.Menu(), "新建代码块…") {
		t.Fatalf("command block management missing from command menu: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("命令发送到所有打开终端"); err != nil {
		t.Fatal(err)
	}
	if d.commandTarget != "all" {
		t.Fatalf("command target = %q", d.commandTarget)
	}
}

func menuHas(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestSFTPContextMenus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-menu", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{
		{Name: "notes.txt", Path: "/notes.txt"},
		{Name: "logs", Path: "/logs", IsDir: true},
	}
	v.fileAt = -1
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if tt.HasText("双击文件编辑 · 右键更多 · ⌘/Ctrl+R 刷新") {
		t.Fatalf("file action bar should not be rendered: %q", tt.Texts())
	}
	if err := tt.RightClick("notes.txt"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !menuHas(menu, "下载") || !menuHas(menu, "编辑") || !menuHas(menu, "重命名") || !menuHas(menu, "删除文件") || !menuHas(menu, "新建文件") {
		t.Fatalf("file menu = %v", menu)
	}
	if menuHas(menu, "上传文件") {
		t.Fatalf("file menu leaked folder actions: %v", menu)
	}
	tt.ClickAt(ui.Point{X: 200, Y: 500})
	tt.RightClick("logs")
	menu = tt.Menu()
	if !menuHas(menu, "新建文件") || !menuHas(menu, "上传文件") || !menuHas(menu, "上传文件夹") || !menuHas(menu, "下载（打包为 ZIP）") || !menuHas(menu, "重命名") || !menuHas(menu, "删除文件夹") {
		t.Fatalf("folder menu = %v", menu)
	}
	if menuHas(menu, "编辑") {
		t.Fatalf("folder menu leaked file actions: %v", menu)
	}
}

func TestSFTPNewFileMenuAndEmptyAreaMenu(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sftp-newfile", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenSFTP
	d.current = h.ID
	d.sftpHost = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{{Name: "logs", Path: "/logs", IsDir: true}}
	v.fileAt = -1
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)

	tt.RightClick("logs")
	menu := tt.Menu()
	if !menuHas(menu, "新建文件") {
		t.Fatalf("folder menu missing new file: %v", menu)
	}
	// Table cell menus are native pop-up menus; open the prompt directly to
	// verify the dialog the menu item invokes.
	d.newFile(h, "/logs")
	frameT(d, tt)
	if !d.prompt.Open || d.prompt.Title != "新建文件" || d.prompt.Label != "文件名" {
		t.Fatalf("new file prompt = %+v", d.prompt)
	}
	d.prompt.Open = false
	d.prompt.Action = nil
	frameT(d, tt)

	v.files = nil
	v.fileAt = -1
	frameT(d, tt)
	if !tt.HasText("这个目录是空的") {
		t.Fatalf("empty state missing: %v", tt.Texts())
	}
	if err := tt.RightClick("这个目录是空的"); err != nil {
		t.Fatal(err)
	}
	menu = tt.Menu()
	if !menuHas(menu, "新建文件") || !menuHas(menu, "新建文件夹") || !menuHas(menu, "刷新目录") {
		t.Fatalf("empty area menu = %v", menu)
	}
}

func TestRemoteEditorRendersWithSyntaxLanguage(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	buf := editor.NewBuffer("package ui\n\nfunc main() {}\n")
	buf.SetLanguage(editor.LanguageFor("main.go"))
	showEditorWindowForTest(d, &remoteEditor{
		Entry: FileEntry{Name: "main.go", Path: "/srv/main.go"},
		State: &editor.State{Buffer: buf, Label: "main.go"},
	})
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("main.go") || !tt.HasText("保存") || !tt.HasText("Go") {
		t.Fatalf("editor texts = %q", tt.Texts())
	}
}

func TestLocalCommandMenuUsesGenericTargets(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	ls.Term.shell = &recordingTermWriter{}
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	rect, ok := tt.Find("命令输入框")
	if !ok {
		t.Fatal("command input not found")
	}
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	if !menuHas(tt.Menu(), "命令发送到激活窗口") || !menuHas(tt.Menu(), "命令发送到所有打开终端") {
		t.Fatalf("local command menu is not generic: %v", tt.Menu())
	}
	if menuHas(tt.Menu(), "命令发送到当前本地终端") {
		t.Fatalf("local-only command target still present: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("命令发送到所有打开终端"); err != nil {
		t.Fatal(err)
	}
	if d.commandTarget != "all" {
		t.Fatalf("command target = %q", d.commandTarget)
	}
}

func TestClosingActiveTabSelectsPreviousTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ids := make([]string, 0, 3)
	for _, name := range []string{"close-a", "close-b", "close-c"} {
		h := saveHost(t, d.app, HostInput{Name: name, Address: "10.0.0.10", Port: 22, AuthMode: AuthAuto})
		ids = append(ids, h.ID)
	}
	d.reloadHosts()
	for _, id := range ids {
		d.ensureHostTab(id)
	}
	d.openHost(ids[1])
	if d.screen != screenHost || d.current != ids[1] {
		t.Fatalf("setup screen=%s current=%s", d.screen, d.current)
	}

	d.closeTabsNow([]workTab{d.tabs[1]})
	if d.screen != screenHost || d.current != ids[0] {
		t.Fatalf("after close screen=%s current=%s, want previous %s", d.screen, d.current, ids[0])
	}
	if len(d.tabs) != 2 {
		t.Fatalf("tabs after close = %+v", d.tabs)
	}

	d.closeTabsNow([]workTab{d.tabs[0]})
	if d.current != ids[2] {
		t.Fatalf("closing first tab current=%s, want %s", d.current, ids[2])
	}
	d.closeTabsNow([]workTab{d.tabs[0]})
	if d.screen != screenLocal || len(d.tabs) != 0 {
		t.Fatalf("after last close screen=%s tabs=%+v", d.screen, d.tabs)
	}
}

func TestCommandBlocksPanelIsSeparateFromInput(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "blocks-host", Address: "10.0.0.30", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.openHost(h.ID)
	d.status[h.ID] = "connected"
	d.termFor(h.ID).shell = &recordingTermWriter{}
	d.settings.CommandBlocks = []CommandBlock{{ID: "cmd_disk", Name: "磁盘", Command: "df -h"}}
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	if _, ok := tt.Find("命令输入框"); ok {
		t.Fatal("command input should start collapsed")
	}

	if err := clickT(d, tt, "展开代码块"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("代码块") || !tt.HasText("磁盘") || !tt.HasText("df -h") {
		t.Fatalf("code block panel missing: %q", tt.Texts())
	}
	if _, ok := tt.Find("命令输入框"); ok {
		t.Fatal("command input opened together with code blocks")
	}
	if err := clickT(d, tt, "全部窗口"); err != nil {
		t.Fatal(err)
	}
	if d.commandTarget != "all" {
		t.Fatalf("target = %q, want all", d.commandTarget)
	}
	if err := clickT(d, tt, "磁盘"); err != nil {
		t.Fatal(err)
	}
	if got := d.termFor(h.ID).shell.(*recordingTermWriter).text(); got != "df -h\r" {
		t.Fatalf("block command sent = %q", got)
	}

	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if _, ok := tt.Find("命令输入框"); !ok {
		t.Fatal("command input missing after opening input panel")
	}
	if tt.HasText("磁盘") {
		t.Fatal("code block panel still visible after opening command input")
	}
}

func TestTabDragReordersTabs(t *testing.T) {
	d := newTestDesk(t)
	defer d.closeAllLocalTerminals()

	lsA := seedLocalSession(t, d)
	lsA.Title = "Alpha"
	d.ensureLocalTab(lsA.ID, lsA.Title)
	lsB := d.addLocalSession()
	lsB.Title = "Beta"
	d.ensureLocalTab(lsB.ID, lsB.Title)
	lsC := d.addLocalSession()
	lsC.Title = "Gamma"
	d.ensureLocalTab(lsC.ID, lsC.Title)
	d.currentLocal = lsA.ID

	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	a, okA := tt.Find("Alpha")
	b, okB := tt.Find("Beta")
	g, okG := tt.Find("Gamma")
	if !okA || !okB || !okG || a.W <= 0 || g.W <= 0 {
		t.Fatalf("tab labels not laid out: %q", tt.Texts())
	}
	assertOrder := func(want ...string) {
		t.Helper()
		if len(d.tabs) != len(want) {
			t.Fatalf("tabs=%+v want %v", d.tabs, want)
		}
		for i := range want {
			if d.tabs[i].Title != want[i] {
				t.Fatalf("tab order = %v, want %v", tabTitles(d.tabs), want)
			}
		}
	}

	// Drag Alpha past Gamma's midpoint: it should land last, not merely swap
	// with Beta, and the strip must keep all three tabs.
	tt.Press(ui.Point{X: a.X + a.W/2, Y: a.Y + a.H/2}, 0)
	tt.MoveTo(ui.Point{X: g.X + g.W - 2, Y: g.Y + 4})
	if !d.tabDrag.active {
		t.Fatalf("drag did not become active: %+v", d.tabDrag)
	}
	verBeforeRelease := d.ver.Get()
	tt.Release(ui.Point{X: g.X + g.W - 2, Y: g.Y + 4})
	assertOrder("Beta", "Gamma", "Alpha")
	if d.ver.Get() == verBeforeRelease {
		t.Fatal("dropping a tab did not rebuild the view")
	}

	// MyGo 1.0 lays the strip out at once: Beta must land in Alpha's old
	// slot at the left end, rather than stay where the alpha tab was, and
	// it must move without another click or animation frame.
	b2, _ := tt.Find("Beta")
	if b2.X >= g.X {
		t.Fatalf("tab did not settle into the first slot: beta=%v gamma=%v", b2.X, g.X)
	}
	tt.Advance(50 * time.Millisecond)
	b2, _ = tt.Find("Beta")
	if b2.X >= g.X {
		t.Fatalf("tab did not settle into the first slot: beta=%v gamma=%v", b2.X, g.X)
	}
	if d.tabDrag.id != "" {
		t.Fatalf("drag state did not finish: %+v", d.tabDrag)
	}

	// A plain click must still activate the tab after the drag handler ran.
	clickT(d, tt, "Beta")
	tt.Advance(400 * time.Millisecond)
	if d.currentLocal != lsB.ID {
		t.Fatalf("click after drag selected %q, want %q", d.currentLocal, lsB.ID)
	}

	// Drag Gamma to the front of the pill row.
	g, okG = tt.Find("Gamma")
	b, okB = tt.Find("Beta")
	if !okG || !okB {
		t.Fatalf("missing tab labels: %q", tt.Texts())
	}
	tt.Press(ui.Point{X: g.X + g.W/2, Y: g.Y + g.H/2}, 0)
	tt.MoveTo(ui.Point{X: b.X + 2, Y: b.Y + 4})
	tt.Release(ui.Point{X: b.X + 2, Y: b.Y + 4})
	assertOrder("Gamma", "Beta", "Alpha")
}

func TestTabHoverHasNoHintTooltip(t *testing.T) {
	d := newTestDesk(t)
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	ls.Title = "Alpha"
	d.ensureLocalTab(ls.ID, ls.Title)
	lsB := seedLocalSession(t, d)
	lsB.Title = "Beta"
	d.ensureLocalTab(lsB.ID, lsB.Title)
	d.currentLocal = ls.ID

	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	a, ok := tt.Find("Alpha")
	if !ok || a.W <= 0 {
		t.Fatalf("tab label not laid out: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: a.X + a.W/2, Y: a.Y + a.H/2})
	frameT(d, tt)
	tt.Advance(800 * time.Millisecond)
	frameT(d, tt)
	if tt.HasText("拖动调整标签顺序，拖出窗口可分离为独立窗口") {
		t.Fatalf("tab hover hint still shown: %q", tt.Texts())
	}
}

func tabTitles(tabs []workTab) []string {
	out := make([]string, len(tabs))
	for i := range tabs {
		out[i] = tabs[i].Title
	}
	return out
}
func TestSFTPViewIsPerHostTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "panel-a", Address: "10.0.0.21", Port: 22})
	b := saveHost(t, d.app, HostInput{Name: "panel-b", Address: "10.0.0.22", Port: 22})
	d.reloadHosts()

	d.openHost(a.ID)
	va := d.prepareSFTPView(a.ID)
	va.filesLoaded = true
	va.filesDir = "/srv/a"
	va.files = []FileEntry{{Name: "a.txt", Path: "/srv/a/a.txt"}}
	d.openSFTPWindow(mustHost(t, d, a.ID))

	d.openHost(b.ID)
	if d.sidePanel != "" {
		t.Fatalf("panel leaked into another host tab: %q", d.sidePanel)
	}
	vb := d.prepareSFTPView(b.ID)
	vb.filesLoaded = true
	vb.filesDir = "/srv/b"
	vb.files = []FileEntry{{Name: "b.txt", Path: "/srv/b/b.txt"}}
	d.openSFTPWindow(mustHost(t, d, b.ID))

	if sftpToolKind(a.ID) != "sftp:"+a.ID || sftpToolKind(b.ID) != "sftp:"+b.ID {
		t.Fatalf("SFTP windows share a kind")
	}
	if va.filesDir != "/srv/a" || len(va.files) != 1 || va.files[0].Name != "a.txt" {
		t.Fatalf("host A SFTP state was overwritten: %+v", va)
	}
	if vb.filesDir != "/srv/b" || len(vb.files) != 1 || vb.files[0].Name != "b.txt" {
		t.Fatalf("host B SFTP state was overwritten: %+v", vb)
	}
	if d.sftpViewIf(a.ID) != va || d.sftpViewIf(b.ID) != vb {
		t.Fatal("hosts did not keep independent SFTP views")
	}
}

// TestTabTitleClickSwitchesWithoutClosing guards the tab strip's press
// routing: clicking a tab's title must activate that tab, not its close
// button, and it must never open the close-session confirmation.
func TestTabTitleClickSwitchesWithoutClosing(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "tab-click", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.ensureHostTab(h.ID)
	hostID := "host:" + h.ID
	for i := range d.tabs {
		if d.tabs[i].ID == hostID {
			d.tabs[i].Title = "切换目标"
		}
	}
	d.ensureTab(workTab{ID: "local:tab-click", Kind: "local", Title: "当前标签"})
	d.activateTab(d.tabs[len(d.tabs)-1])

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	r, ok := tt.Find("切换目标")
	if !ok {
		t.Fatal("inactive tab title not shown")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	frameT(d, tt)
	if d.activeTabID() != hostID {
		t.Fatalf("clicking the tab title activated %q, want %q", d.activeTabID(), hostID)
	}
	if d.confirm.Open {
		t.Fatalf("clicking the tab title opened %q", d.confirm.Title)
	}
}
