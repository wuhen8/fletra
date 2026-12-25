package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// clickWith clicks s with mods held, as a cmd-click selecting a host.
func clickWith(d *desk, tt *ui.Tester, mods ui.Modifiers, s string) error {
	tt.HoldModifiers(mods)
	err := clickT(d, tt, s)
	tt.HoldModifiers(0)
	return err
}

func newTestDesk(t *testing.T) *desk {
	t.Helper()
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d.app.Hub.SetHostKeyPrompt(autoHostKeyPrompt)
	// Most legacy UI tests exercise host list interactions; the real default
	// stays collapsed (covered explicitly by the terminal-first tests). Use
	// the maximum dock height so old full-sidebar scenarios still fit.
	d.bottomPanel = bottomPanelHosts
	d.dockHeight = maxDockHeight
	t.Cleanup(func() {
		d.shuttingDown.Store(true)
		// Let any windowless update that already entered runOnUI finish
		// before the next test starts driving MyGo's process-wide reactive
		// scheduler from this goroutine.
		d.uiMu.Lock()
		if !d.shuttingDown.Load() {
			d.uiMu.Unlock()
			t.Fatal("shutdown flag was cleared while draining updates")
		}
		d.uiMu.Unlock()
		d.app.Close()
	})
	return d
}

func showTabBarForTest(d *desk, activeTabID string) {
	ls := d.addLocalSession()
	ls.Title = "Second"
	d.ensureLocalTab(ls.ID, ls.Title)
	for _, t := range d.tabs {
		if t.ID == activeTabID {
			// Put the active tab first so the first close button belongs to it.
			ordered := []workTab{t}
			for _, other := range d.tabs {
				if other.ID != activeTabID {
					ordered = append(ordered, other)
				}
			}
			d.tabs = ordered
			d.activateTab(t)
			return
		}
	}
}

func TestTerminalFirstDefaultShell(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.bottomPanel = ""
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if tt.HasText("Fletra") || tt.HasText("总览") || tt.HasText("关闭标签") {
		t.Fatalf("terminal-first default still has the old shell chrome: %v", tt.Texts())
	}
	if !tt.HasText("打开本地终端") {
		t.Fatalf("default terminal workspace missing: %v", tt.Texts())
	}
	for _, label := range []string{"主机", "编排", "任务", "SFTP", "主机概况", "设置"} {
		if !tt.HasText(label) {
			t.Fatalf("bottom dock entry %q missing: %v", label, tt.Texts())
		}
	}
}

func TestBottomHostsListAndHostModal(t *testing.T) {
	d := newTestDesk(t)
	d.bottomPanel = ""
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if err := clickT(d, tt, "主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("还没有主机") {
		t.Fatalf("empty host list missing: %q", tt.Texts())
	}
	if err := clickT(d, tt, "新建主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("新建主机") || !tt.HasText("登录凭据") {
		t.Fatalf("host modal missing: %q", tt.Texts())
	}
	if tt.Image() == nil {
		t.Fatal("no frame image")
	}
}

func TestNativeHostWorkspace(t *testing.T) {
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(base).Save(HostInput{
		Name:            "Demo",
		Address:         "127.0.0.1",
		Port:            22,
		Username:        "root",
		AuthMode:        AuthPassword,
		Password:        "secret",
		PasswordChanged: true,
	}); err != nil {
		t.Fatal(err)
	}
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	d.bottomPanel = bottomPanelHosts
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.HasText("Demo") {
		t.Fatalf("host missing from bottom host list: %q", tt.Texts())
	}
	doubleClickLabel(t, tt, "Demo")
	if d.screen != screenHost || d.current == "" {
		t.Fatalf("host did not open: screen=%s current=%s", d.screen, d.current)
	}
	if !tt.HasText("终端区域") || d.tabIndex("host:"+d.current) < 0 {
		t.Fatalf("terminal tab missing: screen=%s current=%s texts=%q", d.screen, d.current, tt.Texts())
	}
	if tt.HasText("详情") || tt.HasText("主机视图") {
		t.Fatalf("removed host tabs still visible: %q", tt.Texts())
	}
	if err := clickT(d, tt, "主机概况"); err != nil {
		t.Fatal(err)
	}
	if d.sidePanel != sidePanelStats || !tt.HasText("连接与身份") {
		t.Fatalf("host overview did not absorb connection details: panel=%q texts=%q", d.sidePanel, tt.Texts())
	}
}

func TestNativeFlowAndDefaults(t *testing.T) {
	d := newTestDesk(t)
	tt := ui.NewTester(d.rootView, 1200, 800)
	d.openFlows()
	frameT(d, tt)
	if d.screen != screenFlow || !tt.HasText("编排设置") || !tt.HasText("输入文件") || !tt.HasText("编排资源包") {
		t.Fatalf("flow editor missing: screen=%s texts=%q", d.screen, tt.Texts())
	}
	if tt.HasText("批量登录") {
		t.Fatalf("old batch execution entry still visible: %q", tt.Texts())
	}
	d.openSettings()
	frameT(d, tt)
	if d.screen != screenSettings || !tt.HasText("复制、右键与命令发送") || !tt.HasText("选中文本后自动复制到剪贴板") || !tt.HasText("启用终端执行日志") {
		t.Fatalf("settings terminal page missing: screen=%s texts=%q", d.screen, tt.Texts())
	}
	if err := clickT(d, tt, "SSH 与连接"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("启动时自动只读导入到指定分组（默认 ssh_config）") {
		t.Fatalf("settings SSH page missing: %q", tt.Texts())
	}
	if err := clickT(d, tt, "任务日志"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("启用任务日志") || !tt.HasText("成功日志目录") || tt.HasText("启用终端执行日志") {
		t.Fatalf("settings orchestration log page missing or mixed: %q", tt.Texts())
	}
}

func TestTerminalGridScrollbackAndSelection(t *testing.T) {
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHosts(base).Save(HostInput{
		Name: "term", Address: "127.0.0.1", Port: 22, Username: "root",
		AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := d.termFor(h.ID)
	for i := 0; i < 45; i++ {
		ts.emu.WriteString("history line " + itoa(i) + " with some text\r\n")
	}
	d.screen, d.current = screenHost, h.ID
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if ts.geom.cols < 80 || ts.geom.rows < 10 {
		t.Fatalf("terminal grid did not fit the window: %+v", ts.geom)
	}
	if ts.emu.ScrollbackLen() == 0 {
		t.Fatal("expected scrollback after 45 lines")
	}
	ts.scroll = 4
	frameT(d, tt)
	if ts.geom.scroll != 4 {
		t.Fatalf("scrollback offset not rendered: %+v", ts.geom)
	}
	line := ts.emu.ScrollbackLen() - 1
	ts.sel = termSelection{active: true, anchor: termPos{line: line, x: 0}, focus: termPos{line: line, x: 15}}
	if text := ts.selectionText(); !strings.Contains(text, "history") {
		t.Fatalf("selection text = %q", text)
	}
}

func TestHostKeyPromptModal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.hostKeyCurrent = &hostKeyPromptRequest{
		address:     "127.0.0.1:2222",
		fingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG",
		keyType:     "ssh-ed25519",
		reply:       make(chan HostKeyDecision, 1),
	}
	d.hostKeyModal = true
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	for _, want := range []string{"首次连接，确认主机指纹", "SHA256 指纹", "保存并连接", "单次登录", "取消", "127.0.0.1:2222"} {
		if !tt.HasText(want) {
			t.Fatalf("host key prompt missing %q: %q", want, tt.Texts())
		}
	}
	if err := clickT(d, tt, "取消"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.hostKeyModal || d.hostKeyCurrent != nil {
		t.Fatal("cancel did not close host key prompt")
	}
}

func TestTerminalPointerPosUsesCanvasLocalCoords(t *testing.T) {
	ts := newTermState()
	ts.geom = termGeom{
		cellW: 10, cellH: 20,
		offX: 200, offY: 100,
		localX: 40, localY: 30,
		cols: 20, rows: 10, history: 5, scroll: 1,
	}
	pos, ok := ts.pointerPos(95, 92)
	if !ok {
		t.Fatal("pointer inside the canvas was rejected")
	}
	if pos.x != 5 || pos.line != 7 {
		t.Fatalf("pointer mapped to %+v, want col 5 line 7", pos)
	}
	if _, ok := ts.pointerPos(10, 20); ok {
		t.Fatal("pointer outside the canvas was accepted")
	}
}

func TestTerminalDragSelectsText(t *testing.T) {
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHosts(base).Save(HostInput{
		Name: "Drag", Address: "127.0.0.1", Port: 22, Username: "root",
		AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	d.settings.AutoCopySelection = false
	ts := d.termFor(h.ID)
	ts.emu.WriteString("alpha beta gamma\r\nsecond line\r\n")
	d.screen, d.current = screenHost, h.ID
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if found, ok := tt.Find("主机终端 Drag"); !ok || found.W < 100 {
		t.Fatalf("terminal canvas not found: %+v %v", found, ok)
	}
	startX := ts.geom.offX + ts.geom.cellW*2.5
	startY := ts.geom.offY + ts.geom.cellH*0.5
	endX := ts.geom.offX + ts.geom.cellW*8.5
	tt.Press(ui.Point{X: startX, Y: startY}, 0)
	tt.MoveTo(ui.Point{X: endX, Y: startY})
	tt.Release(ui.Point{X: endX, Y: startY})
	if !ts.sel.active {
		t.Fatal("drag did not start a terminal selection")
	}
	text := ts.selectionText()
	if text != "pha bet" {
		t.Fatalf("selected text = %q, want %q", text, "pha bet")
	}
}

func TestTerminalReleasePositionCompletesSelection(t *testing.T) {
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHosts(base).Save(HostInput{
		Name: "Release", Address: "127.0.0.1", Port: 22, Username: "root",
		AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	d.settings.AutoCopySelection = false
	ts := d.termFor(h.ID)
	ts.emu.WriteString("alpha beta gamma\r\nsecond line\r\n")
	d.screen, d.current = screenHost, h.ID
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	startX := ts.geom.offX + ts.geom.cellW*0.5
	startY := ts.geom.offY + ts.geom.cellH*0.5
	endX := ts.geom.offX + ts.geom.cellW*8.5
	tt.Press(ui.Point{X: startX, Y: startY}, 0)
	// Release at the final endpoint without a separate Move: this is the
	// coalesced-pointer case that used to truncate copied selections.
	tt.Release(ui.Point{X: endX, Y: startY})
	if !ts.sel.active {
		t.Fatal("release did not complete the selection")
	}
	if text := ts.selectionText(); text != "alpha bet" {
		t.Fatalf("selected text = %q, want %q", text, "alpha bet")
	}
}

func TestImportSSHConfigIntoHosts(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "config")
	key := filepath.Join(t.TempDir(), "id_test")
	cert := key + "-cert.pub"
	body := "Host demo\n  HostName 127.0.0.1\n  User tester\n  Port 2222\n  IdentityFile " + key + "\n  CertificateFile " + cert + "\n"
	if err := os.WriteFile(cfg, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 {
		t.Fatalf("sync result = %+v", res)
	}
	d.reloadHosts()
	if len(d.hosts) != 1 {
		t.Fatalf("hosts = %+v", d.hosts)
	}
	h := d.hosts[0]
	if h.Name != "demo" || h.Address != "127.0.0.1" || h.Port != 2222 || h.Username != "tester" || h.KeyPath != key || h.CertificatePath != cert || h.Group != "本地" {
		t.Fatalf("imported host = %+v", h)
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	if len(d.hosts) != 1 {
		t.Fatalf("second sync duplicated hosts: %+v", d.hosts)
	}
}

func TestAutoSyncOnStartupUsesLocalGroup(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host auto-box\n  HostName 192.0.2.50\n  User deploy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := base.Store.Settings()
	s.SSHConfigPath = cfg
	s.SSHConfigGroup = "本地"
	if err := base.Store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	base.Close()
	d, err := newDeskWithSSHSync(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	if len(d.hosts) != 1 || d.hosts[0].Name != "auto-box" || d.hosts[0].Group != "本地" {
		t.Fatalf("auto sync hosts = %+v", d.hosts)
	}
}

func TestAutoSyncDefaultsToSSHConfigGroup(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host auto-default\n  HostName 192.0.2.60\n  User deploy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := base.Store.Settings()
	s.SSHConfigPath = cfg
	s.SSHConfigGroup = ""
	if err := base.Store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	base.Close()
	d, err := newDeskWithSSHSync(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	if len(d.hosts) != 1 || d.hosts[0].Group != "ssh_config" {
		t.Fatalf("default auto sync hosts = %+v", d.hosts)
	}
	if !containsSSHGroup(d.app.Store.Groups(), "ssh_config") {
		t.Fatalf("ssh_config group missing: %v", d.app.Store.Groups())
	}
}

func TestNativeGroupAndCSVImportUI(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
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
	frameT(d, tt)
	if tt.HasText("管理分组") {
		t.Fatalf("old group manager entry still visible: %q", tt.Texts())
	}
	if err := tt.RightClick("生产"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	menu := tt.Menu()
	for _, want := range []string{"新建连接", "新建分组", "重命名分组", "删除分组"} {
		found := false
		for _, item := range menu {
			if item == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("group context menu missing %q: %v", want, menu)
		}
	}
	if err := tt.ChooseMenuItem("新建连接"); err != nil {
		t.Fatal(err)
	}
	if !d.hostModal || d.hostForm.Group != "生产" {
		t.Fatalf("new connection did not preselect group: modal=%v group=%q", d.hostModal, d.hostForm.Group)
	}

	d.hostModal = false
	d.csvModal = true
	frameT(d, tt)
	if !tt.HasText("批量导入主机") || !tt.HasText("下载模板") || !tt.HasText("root 执行密码") {
		t.Fatalf("csv modal missing: %q", tt.Texts())
	}

	d.csvModal = false
	d.openNewHost()
	frameT(d, tt)
	if !tt.HasText("登录用户") || !tt.HasText("root 执行密码（编排 su 用）") {
		t.Fatalf("host root fields missing: %q", tt.Texts())
	}
}

func TestGroupContextMenuRenameAndDelete(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.Store.AddGroup("生产"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		Name: "prod-a", Address: "127.0.0.1", Port: 22, Username: "root", Group: "生产", AuthMode: AuthAuto,
	}); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.promptNewGroup(nil)
	d.prompt.Value = "测试"
	d.runPrompt()
	if gs := d.app.Store.Groups(); !containsSSHGroup(gs, "测试") {
		t.Fatalf("create from prompt failed: %v", gs)
	}
	d.promptRenameGroup("生产")
	d.prompt.Value = "研发"
	d.runPrompt()
	if gs := d.app.Store.Groups(); !containsSSHGroup(gs, "研发") || containsSSHGroup(gs, "生产") {
		t.Fatalf("rename did not update groups: %v", gs)
	}
	d.reloadHosts()
	if len(d.hostsInGroup("研发")) != 1 || len(d.hostsInGroup("生产")) != 0 {
		t.Fatalf("rename did not move host: 研发=%d 生产=%d", len(d.hostsInGroup("研发")), len(d.hostsInGroup("生产")))
	}
	d.removeGroupNow("研发")
	if gs := d.app.Store.Groups(); containsSSHGroup(gs, "研发") {
		t.Fatalf("delete did not remove group: %v", gs)
	}
	d.reloadHosts()
	if len(d.hostsInGroup("研发")) != 0 || len(d.hostsInGroup("")) != 1 {
		t.Fatalf("delete did not move host to ungrouped: 研发=%d 未分组=%d", len(d.hostsInGroup("研发")), len(d.hostsInGroup("")))
	}
}

func TestGroupContextMenuImportsIntoGroup(t *testing.T) {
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
	if err := tt.RightClick("生产"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	found := false
	for _, item := range menu {
		if item == "导入主机到「生产」" {
			found = true
		}
	}
	if !found {
		t.Fatalf("group context menu = %v", menu)
	}
	if err := tt.ChooseMenuItem("导入主机到「生产」"); err != nil {
		t.Fatal(err)
	}
	if !d.csvModal || d.csvGroup != "生产" {
		t.Fatalf("csv import modal=%v group=%q", d.csvModal, d.csvGroup)
	}
}

func TestSettingsUsesOwnWindowWithoutMainTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	if d.screen != screenSettings || d.tabIndex("settings") >= 0 || len(d.tabs) != 0 {
		t.Fatalf("settings should not create a main tab: screen=%s tab=%d tabs=%+v", d.screen, d.tabIndex("settings"), d.tabs)
	}
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	if !tt.HasText("复制、右键与命令发送") || tt.HasText("关闭标签") {
		t.Fatalf("settings view or tab strip wrong: %v", tt.Texts())
	}
}

func TestHostTerminalUsesCompactChromeAndResizableDock(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	canvas, ok := tt.Find("终端区域")
	if !ok {
		t.Fatal("terminal area label not found")
	}
	if canvas.H < 500 {
		t.Fatalf("terminal area too short: %.1f", canvas.H)
	}
	if canvas.Y > 70 {
		t.Fatalf("host header still taking space: terminal starts at %.1f", canvas.Y)
	}
	if tt.HasText("命令输入框") {
		t.Fatal("command sender should start collapsed")
	}
	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	input, ok := tt.Find("命令输入框")
	if !ok {
		t.Fatal("command input not found after expanding")
	}
	if input.H < 72 {
		t.Fatalf("command input too short: %.1f", input.H)
	}
	for _, text := range tt.Texts() {
		if text == "Enter 发送；Shift+Enter 换行" {
			t.Fatal("redundant command input hint row is still shown")
		}
	}
	if _, ok := tt.Find("调整底栏高度"); !ok {
		t.Fatal("resize handle for the bottom dock not found")
	}
	if err := clickT(d, tt, "收起命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if tt.HasText("命令输入框") {
		t.Fatal("command sender did not collapse")
	}
}

func TestHostCommandDockTooltipShows(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	rect, ok := tt.Find("展开命令输入")
	if !ok {
		t.Fatal("command dock button not found")
	}
	tt.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	frameT(d, tt)
	tt.Advance(700 * time.Millisecond)
	frameT(d, tt)
	if !tt.HasText("展开命令输入框") {
		t.Fatalf("dock tooltip did not show: %q", tt.Texts())
	}
}

func TestHostTabDotsUseGreenAndRed(t *testing.T) {
	if dot, tip := hostTabDotStatus("connected"); dot != "connected" || tip != "已连接" {
		t.Fatalf("connected dot = %q %q", dot, tip)
	}
	for _, st := range []string{"", "error", "connecting"} {
		if dot, _ := hostTabDotStatus(st); dot != "error" {
			t.Fatalf("status %q dot = %q, want red", st, dot)
		}
	}
}

func TestMixedTabCloseClosesDisconnectedFirst(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	var hosts []HostSummary
	for _, in := range []HostInput{
		{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"},
		{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"},
		{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"},
	} {
		h, err := NewHosts(d.app).Save(in)
		if err != nil {
			t.Fatal(err)
		}
		hosts = append(hosts, h)
	}
	d.reloadHosts()
	for i, h := range hosts {
		d.ensureHostTab(h.ID)
		d.terms[h.ID] = d.termFor(h.ID)
		if i != 1 {
			d.terms[h.ID].shell = shotTermWriter{}
			d.status[h.ID] = "connected"
		}
	}
	d.current = hosts[0].ID
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	d.requestCloseTabs(append([]workTab(nil), d.tabs...))
	frameT(d, tt)
	if len(d.tabs) != 2 || d.status[hosts[1].ID] != "" {
		t.Fatalf("disconnected tab should close before prompt: tabs=%d status=%q", len(d.tabs), d.status[hosts[1].ID])
	}
	if !d.confirm.Open || !tt.HasText("关闭 2 个终端") {
		t.Fatalf("live tabs should prompt: open=%v texts=%q", d.confirm.Open, tt.Texts())
	}
	if err := clickT(d, tt, "关闭终端"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if len(d.tabs) != 0 || d.screen != screenLocal {
		t.Fatalf("confirm should close live tabs: tabs=%d screen=%s", len(d.tabs), d.screen)
	}
}

func TestTabContextMenuCloseItems(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	d.status[h.ID] = ""
	if ts := d.terms[h.ID]; ts != nil {
		ts.connecting.Store(false)
	}
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	rect := d.tabRects["host:"+h.ID]
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	frameT(d, tt)
	menu := tt.Menu()
	for _, label := range []string{"重连", "关闭左边标签", "关闭右边标签", "关闭全部标签", "断开连接的标签", "强制关闭所有标签"} {
		if !menuHas(menu, label) {
			t.Fatalf("tab menu missing %q: %v", label, menu)
		}
	}
	if err := tt.ChooseMenuItem("断开连接的标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if len(d.hostTabs()) != 0 || len(d.tabs) != 1 {
		t.Fatalf("disconnected-only close should remove host tab and keep local tab: tabs=%d", len(d.tabs))
	}
}

func TestHostTabCloseAsksThenCloses(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	d.termFor(h.ID).shell = shotTermWriter{}
	d.status[h.ID] = "connected"
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.confirm.Open || !tt.HasText("关闭 SSH 会话") || !tt.HasText("下次不再询问") {
		t.Fatalf("close confirm missing: open=%v texts=%q", d.confirm.Open, tt.Texts())
	}
	if len(d.hostTabs()) != 1 || d.status[h.ID] != "connected" {
		t.Fatalf("cancel path changed state: tabs=%d status=%q", len(d.hostTabs()), d.status[h.ID])
	}
	if err := clickT(d, tt, "取消"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.confirm.Open || len(d.hostTabs()) != 1 || d.status[h.ID] != "connected" {
		t.Fatalf("cancel should keep live tab: open=%v tabs=%d status=%q", d.confirm.Open, len(d.hostTabs()), d.status[h.ID])
	}
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.confirm.Open {
		t.Fatal("second close did not ask again")
	}
	if err := clickT(d, tt, "关闭终端"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if len(d.hostTabs()) != 0 || d.status[h.ID] != "" || d.screen != screenLocal {
		t.Fatalf("confirmed close should remove tab: tabs=%d status=%q screen=%s", len(d.hostTabs()), d.status[h.ID], d.screen)
	}
}

func TestSkipCloseConfirmRemembersChoice(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	d.termFor(h.ID).shell = shotTermWriter{}
	d.status[h.ID] = "connecting"
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if err := clickT(d, tt, "下次不再询问"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if err := clickT(d, tt, "关闭终端"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.settings.SkipCloseConfirm {
		t.Fatal("checkbox did not persist skip choice")
	}
	if st := d.app.Store.Settings(); !st.SkipCloseConfirm {
		t.Fatal("skip choice not written to store")
	}
	h2 := saveHost(t, d.app, HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h2.ID)
	d.termFor(h2.ID).shell = shotTermWriter{}
	d.status[h2.ID] = "connected"
	showTabBarForTest(d, "host:"+h2.ID)
	frameT(d, tt)
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.confirm.Open || len(d.hostTabs()) != 0 {
		t.Fatalf("skip choice should close without prompt: open=%v tabs=%d", d.confirm.Open, len(d.hostTabs()))
	}
}

func TestNativeTaskEditorSeparatesHostsFromFlow(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "task-web-1", Address: "10.0.0.31", Port: 22,
		Username: "deploy", Group: "web", AuthMode: AuthAuto,
	})
	d.reloadHosts()
	d.newFlow()
	d.flowDraft.Name = "任务界面资源包"
	d.flowDraft.Script = "echo task-ui\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	flowID := d.flowDraft.ID
	d.newTaskForFlow(flowID)
	d.taskDraft.Name = "任务界面测试"
	d.taskDraft.HostIDs = []string{h.ID}
	if !d.saveTaskDraft(true) {
		t.Fatal(d.settingsErr)
	}
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	if d.screen != screenTask || !tt.HasText("任务设置") || !tt.HasText("编排资源包") || !tt.HasText("主机选择") || !tt.HasText("运行结果") {
		t.Fatalf("task editor missing: screen=%s texts=%q", d.screen, tt.Texts())
	}
	if tt.HasText("目标主机") {
		t.Fatalf("flow target widget leaked into task screen: %q", tt.Texts())
	}
	task, ok := d.taskByID(d.currentTask)
	if !ok || task.FlowID != flowID || len(task.HostIDs) != 1 || len(task.Groups) != 0 {
		t.Fatalf("persisted task = %+v", task)
	}
	flow, ok := d.flowByID(flowID)
	if !ok || flow.Name != "任务界面资源包" {
		t.Fatalf("flow package = %+v", flow)
	}
}

func TestTerminalDockUsesCompactToolbar(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "dock-compact", Address: "10.0.0.50", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	bar, ok := tt.Find("终端工具栏")
	if !ok {
		t.Fatal("terminal toolbar not found")
	}
	if bar.H != 24 {
		t.Fatalf("terminal toolbar height = %.1f, want 24", bar.H)
	}
	for _, label := range []string{"展开代码块", "展开命令输入"} {
		button, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s not found", label)
		}
		if button.W != 24 || button.H != 24 {
			t.Fatalf("%s button = %.0fx%.0f, want 24x24", label, button.W, button.H)
		}
	}
}
