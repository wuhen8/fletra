package ui

import (
	"fmt"
	"testing"

	"github.com/wuhen8/fletra/internal/commandblock"

	"github.com/egoist/mygo/ui"
)

func clickMenuLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if menuHas(tt.Menu(), label) {
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("choose menu item %q: %v", label, err)
		}
		return
	}
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("menu label %q not found: %v", label, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

func TestUICommandBlocksShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("ROOT_PASSWORD", "root-secret"); err != nil {
		t.Fatal(err)
	}
	d.settings.CommandBlocks = []CommandBlock{{
		ID:   "block-jump",
		Name: "登录跳板机",
		Command: "ssh root@10.0.0.12\n{{@enter}}\n{{@expect \"Password:\" 10s}}\n" +
			"{{secret.ROOT_PASSWORD}}\n{{@enter}}\nwhoami\n{{@enter}}",
	}}
	d.openCommandEdit("block-jump")
	writeShot(t, "/tmp/ui-command-blocks-interactive.png", d.view, 1358, 855)
	writeShot(t, "/tmp/ui-command-blocks-interactive-760.png", d.view, 1358, 760)
}

func TestUICommandBlockInsertMenu(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("ROOT_PASSWORD", "root-secret"); err != nil {
		t.Fatal(err)
	}
	d.openCommands()
	tt := ui.NewTester(d.rootView, 1358, 760)
	frameT(d, tt)
	if err := clickT(d, tt, "插入操作"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-command-insert-menu.png", tt)
	clickMenuLabel(t, tt, "回车")
	frameT(d, tt)
	if d.commandForm.Command != "{{@enter}}" {
		t.Fatalf("after Enter = %q", d.commandForm.Command)
	}
	if err := clickT(d, tt, "插入操作"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	clickMenuLabel(t, tt, "等待 2s")
	frameT(d, tt)
	if d.commandForm.Command != "{{@enter}}\n{{@wait 2s}}" {
		t.Fatalf("after Wait = %q", d.commandForm.Command)
	}
	if err := clickT(d, tt, "插入操作"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	clickMenuLabel(t, tt, "加密变量…")
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-command-secret-picker.png", tt)
	clickMenuLabel(t, tt, "ROOT_PASSWORD")
	frameT(d, tt)
	if d.commandForm.Command != "{{@enter}}\n{{@wait 2s}}\n{{secret.ROOT_PASSWORD}}" {
		t.Fatalf("after secret = %q", d.commandForm.Command)
	}
	if _, interactive, err := commandblock.Parse(d.commandForm.Command); err != nil || !interactive {
		t.Fatalf("inserted block = %v, %v", interactive, err)
	}
}

func TestUIEnglishCommandBlocksModal(t *testing.T) {
	d := newEnglishShotDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("ROOT_PASSWORD", "root-secret"); err != nil {
		t.Fatal(err)
	}
	d.settings.CommandBlocks = []CommandBlock{{
		ID:      "block-jump",
		Name:    "Jump host login",
		Command: "ssh root@10.0.0.12\n{{@enter}}\n{{@expect \"Password:\" 10s}}\n{{secret.ROOT_PASSWORD}}\n{{@enter}}\nwhoami\n{{@enter}}",
	}}
	d.openCommandEdit("block-jump")
	tt := ui.NewTester(d.rootView, 1358, 760)
	frameT(d, tt)
	assertNoHan(t, "English command block modal", tt.Texts())
	writeTesterShot(t, "/tmp/ui-en-command-blocks.png", tt)
	if err := clickT(d, tt, "Insert action"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	assertNoHan(t, "English command insert menu", tt.Texts())
	writeTesterShot(t, "/tmp/ui-en-command-insert-menu.png", tt)
	clickMenuLabel(t, tt, "Encrypted variable…")
	frameT(d, tt)
	assertNoHan(t, "English encrypted variable picker", tt.Texts())
	writeTesterShot(t, "/tmp/ui-en-secret-picker.png", tt)
}

func TestUISecretInsertAvoidsActionLine(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("ROOT_PASSWORD", "root-secret"); err != nil {
		t.Fatal(err)
	}
	d.openCommands()
	d.commandForm.Command = "{{@enter}}"
	d.commandResetCaret = true
	d.commandSelStart, d.commandSelEnd = 0, 0
	tt := ui.NewTester(d.rootView, 1358, 760)
	frameT(d, tt)
	if err := clickT(d, tt, "插入操作"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	clickMenuLabel(t, tt, "加密变量…")
	frameT(d, tt)
	clickMenuLabel(t, tt, "ROOT_PASSWORD")
	frameT(d, tt)
	if d.commandForm.Command != "{{secret.ROOT_PASSWORD}}\n{{@enter}}" {
		t.Fatalf("secret insertion = %q", d.commandForm.Command)
	}
}

func TestUICommandBlockFormatError(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openCommands()
	d.commandForm.Command = "ssh root@10.0.0.12\n{{@enter}} trailing\n{{@wait nope}}\n{{secret.BAD-NAME}}"
	tokens := scanBlockTokens(d.commandForm.Command)
	invalid := 0
	for _, token := range tokens {
		if !token.Valid {
			invalid++
		}
	}
	if invalid != 3 {
		t.Fatalf("invalid tokens = %d: %+v", invalid, tokens)
	}
	if err := blockFormatError(d.commandForm.Command); err == nil {
		t.Fatal("invalid block reported no format error")
	}
	tt := ui.NewTester(d.rootView, 1358, 760)
	frameT(d, tt)
	if !tt.HasText("格式错误：") {
		t.Fatalf("format error not shown: %v", tt.Texts())
	}
	writeTesterShot(t, "/tmp/ui-command-block-error.png", tt)
}

func TestUIBlockSecretPickerManyVariables(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		name := fmt.Sprintf("TOKEN_%02d", i)
		if err := d.app.SaveSecretVariable(name, "value"); err != nil {
			t.Fatal(err)
		}
	}
	d.openCommands()
	tt := ui.NewTester(d.rootView, 1200, 700)
	frameT(d, tt)
	if err := clickT(d, tt, "插入操作"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	clickMenuLabel(t, tt, "加密变量…")
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-command-secret-picker-many.png", tt)
	if !tt.HasText("TOKEN_00") {
		t.Fatalf("first variable missing: %v", tt.Texts())
	}
	d.blockSecretQuery = "TOKEN_29"
	frameT(d, tt)
	if !tt.HasText("TOKEN_29") || tt.HasText("TOKEN_00") {
		t.Fatalf("search did not filter: %v", tt.Texts())
	}
	writeTesterShot(t, "/tmp/ui-command-secret-picker-search.png", tt)
}

func TestUICommandBlockPanelPlusAndContextMenu(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	d.status[h.ID] = "connected"
	d.settings.CommandBlocks = []CommandBlock{{ID: "cmd_disk", Name: "查看磁盘", Command: "df -h"}}
	d.bottomPanel = bottomPanelBlocks
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("添加代码块") {
		t.Fatalf("plus button missing: %v", tt.Texts())
	}
	if err := clickT(d, tt, "添加代码块"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.commandsModal || d.commandForm.ID != "" {
		t.Fatalf("plus did not open blank editor: modal=%v form=%+v", d.commandsModal, d.commandForm)
	}
	d.commandsModal = false
	frameT(d, tt)
	if err := tt.RightClick("查看磁盘"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !menuHas(tt.Menu(), "编辑代码块") || !menuHas(tt.Menu(), "删除代码块") {
		t.Fatalf("row context menu missing: %v", tt.Menu())
	}
	writeTesterShot(t, "/tmp/ui-block-context-menu.png", tt)
	clickMenuLabel(t, tt, "编辑代码块")
	frameT(d, tt)
	if !d.commandsModal || d.commandForm.ID != "cmd_disk" || d.commandForm.Command != "df -h" {
		t.Fatalf("edit did not load block: modal=%v form=%+v", d.commandsModal, d.commandForm)
	}
}

func TestSaveCommandBlockRejectsBadFormat(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openCommands()
	d.commandForm = commandForm{Name: "bad", Command: "{{@wait nope}}"}
	d.saveCommandBlock()
	if len(d.settings.CommandBlocks) != 0 || !d.commandsModal || blockFormatError(d.commandForm.Command) == nil {
		t.Fatalf("bad block saved: blocks=%d modal=%v", len(d.settings.CommandBlocks), d.commandsModal)
	}
	d.commandForm = commandForm{Name: "查看磁盘", Command: "df -h"}
	d.saveCommandBlock()
	if len(d.settings.CommandBlocks) != 1 || d.commandsModal {
		t.Fatalf("valid block not saved: blocks=%d modal=%v err=%q", len(d.settings.CommandBlocks), d.commandsModal, d.commandsErr)
	}
}

func TestUICommandBlockErrorKeepsModalHeight(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openCommands()
	d.commandForm.Command = "df -h"
	tt := ui.NewTester(d.rootView, 1358, 760)
	frameT(d, tt)
	before, ok := tt.Find("添加代码块")
	if !ok {
		t.Fatal("modal title not found")
	}
	if !tt.HasText("格式正常") {
		t.Fatalf("valid status missing: %v", tt.Texts())
	}
	d.commandForm.Command = "{{@wait nope}}"
	frameT(d, tt)
	if tt.HasText("格式正常") || !tt.HasText("格式错误") {
		t.Fatalf("error status missing: %v", tt.Texts())
	}
	after, ok := tt.Find("添加代码块")
	if !ok {
		t.Fatal("modal title not found after error")
	}
	if before.Y != after.Y || before.H != after.H {
		t.Fatalf("modal height changed: before=%+v after=%+v", before, after)
	}
	writeTesterShot(t, "/tmp/ui-command-block-error.png", tt)
}
