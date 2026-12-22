package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/localshell"
)

func seedLocalShot(t *testing.T) *desk {
	t.Helper()
	d := newTestDesk(t)
	ls := d.addLocalSession()
	d.currentLocal = ls.ID
	d.screen = screenLocal
	ls.ShellPath = localshell.LocalShellSpecFor("bash").Path
	ls.Term = newTermState()
	ls.Term.shell = shotTermWriter{}
	ls.Term.emu.WriteString("$ whoami\r\nuser\r\n$ pwd\r\n/Users/user\r\n$ ")
	d.ensureLocalTab(ls.ID, ls.Title)
	return d
}

func TestUILocalTerminalShot(t *testing.T) {
	d := seedLocalShot(t)
	defer d.app.Close()
	writeShot(t, "/tmp/ui-local-new.png", d.view, 1358, 855)
}

func TestUILocalTerminalDarkShot(t *testing.T) {
	d := seedLocalShot(t)
	defer d.app.Close()
	tester := ui.NewTesterWith(d.rootView, 1358, 855, ui.TesterOptions{Dark: true})
	tester.Frame()
	writeTesterShot(t, "/tmp/ui-local-dark.png", tester)
}

func TestUILocalTerminalCommandShot(t *testing.T) {
	d := seedLocalShot(t)
	defer d.app.Close()
	tester := ui.NewTester(d.rootView, 1358, 855)
	tester.Frame()
	if err := tester.Click("展开命令输入"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	d.commandText = "tail -f /var/log/system.log"
	tester.Frame()
	writeTesterShot(t, "/tmp/ui-local-sender.png", tester)
}

func TestUISettingsShellShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.ensureSettingsTab()
	d.screen = screenSettings
	d.settingsTab = "terminal"
	writeShot(t, "/tmp/ui-settings-shell.png", d.view, 1358, 980)
}

func TestUILocalTargetMenuShot(t *testing.T) {
	d := seedLocalShot(t)
	defer d.app.Close()
	tester := ui.NewTester(d.rootView, 1358, 855)
	tester.Frame()
	if err := tester.Click("展开命令输入"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	rect, ok := tester.Find("命令输入框")
	if !ok {
		t.Fatal("command input not found")
	}
	tester.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tester.Frame()
	writeTesterShot(t, "/tmp/ui-local-target-menu.png", tester)
}

func TestUISettingsLogsShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.ensureSettingsTab()
	d.screen = screenSettings
	d.settingsTab = "logs"
	d.settings.LogEnabled = true
	d.settings.LogDir = "/Users/me/Library/Logs/Fletra"
	d.settings.LogFileName = "fletra-${date}.log"
	d.settings.TaskLogEnabled = true
	d.settings.TaskLogSuccessDir = "/Users/me/Library/Logs/Fletra/Tasks"
	d.settings.TaskLogSuccessName = "task-success-${date}.log"
	d.settings.TaskLogFailureDir = "/Users/me/Library/Logs/Fletra/Tasks"
	d.settings.TaskLogFailureName = "task-failure-${date}.log"
	writeShot(t, "/tmp/ui-settings-logs.png", d.view, 1358, 1050)
}
