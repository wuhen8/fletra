package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/localshell"
)

func liveHostTab(t *testing.T, d *desk) workTab {
	t.Helper()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.terms[h.ID] = d.termFor(h.ID)
	d.terms[h.ID].shell = shotTermWriter{}
	d.status[h.ID] = "connected"
	for _, tab := range d.tabs {
		if tab.ID == "host:"+h.ID {
			return tab
		}
	}
	t.Fatalf("host tab for %s not found", h.ID)
	return workTab{}
}

func TestActiveWorkCountsLiveHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tab := liveHostTab(t, d)
	if work := d.activeWork(); work.Connections != 1 || !d.hasActiveWork() {
		t.Fatalf("active work = %+v, want one connection", work)
	}
	d.terms[tab.HostID].shell = nil
	d.status[tab.HostID] = ""
	if d.hasActiveWork() {
		t.Fatalf("disconnected host still counts as active work")
	}
}

func TestQuitPromptTextListsWork(t *testing.T) {
	SetLanguage(LanguageChinese)
	t.Cleanup(func() { SetLanguage(LanguageChinese) })
	d := newTestDesk(t)
	defer d.app.Close()
	title, message, detail := d.quitPromptText(activeWork{Connections: 2, LocalCommands: 1, Tasks: 1, Transfers: 1})
	if title != "退出 Fletra？" || message == "" {
		t.Fatalf("quit prompt title/message = %q / %q", title, message)
	}
	for _, want := range []string{"2 个连接正在使用", "1 个本地终端命令正在运行", "1 个任务正在运行", "文件传输仍在进行", "未保存的工作可能会丢失"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail %q missing %q", detail, want)
		}
	}
}

func TestQuitPromptUsesInjectedConfirmer(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	liveHostTab(t, d)
	entered := make(chan struct{})
	release := make(chan struct{})
	d.quitConfirm = func(title, message, detail string) bool {
		if title != "退出 Fletra？" || !strings.Contains(detail, "1 个连接正在使用") {
			t.Errorf("prompt = %q / %q / %q", title, message, detail)
		}
		close(entered)
		<-release
		return true
	}
	done := make(chan struct{}, 1)
	if started := d.promptQuit(func() { done <- struct{}{} }); !started {
		t.Fatal("first prompt did not start")
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not enter the injected confirmer")
	}
	if started := d.promptQuit(func() { t.Error("second prompt ran") }); started {
		t.Fatal("second prompt should be coalesced")
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("confirmed prompt did not run its callback")
	}
	if d.closePrompting.Load() {
		t.Fatal("prompt state stayed open")
	}
}

func TestQuitPromptCancelKeepsRunning(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.quitConfirm = func(title, message, detail string) bool { return false }
	ran := make(chan struct{}, 1)
	d.promptQuit(func() { ran <- struct{}{} })
	select {
	case <-ran:
		t.Fatal("canceled prompt ran its callback")
	case <-time.After(100 * time.Millisecond):
	}
	if d.closePrompting.Load() {
		t.Fatal("prompt state stayed open after cancel")
	}
}

func TestIdleLocalTabClosesWithoutPrompt(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()
	sh, err := localshell.StartLocalShellSpec(localshell.Choice{Path: "/bin/sh", Args: []string{"-i"}}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	sh.AttachOutput(nil)
	ls := d.addLocalSession()
	ls.Term.shell = sh
	d.ensureLocalTab(ls.ID, ls.Title)
	if d.localSessionCommandRunning(ls) {
		t.Fatal("new shell at prompt reported a running command")
	}
	d.requestCloseTabs([]workTab{{ID: ls.ID, Kind: "local", HostID: ls.ID, Title: ls.Title}})
	if d.confirm.Open {
		t.Fatal("idle local tab should close without asking")
	}
	if len(d.tabs) != 0 {
		t.Fatalf("idle local tab was kept: %d tabs", len(d.tabs))
	}
}

func TestBusyLocalTabPrompts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()
	sh, err := localshell.StartLocalShellSpec(localshell.Choice{Path: "/bin/sh", Args: []string{"-i"}}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	sh.AttachOutput(nil)
	ls := d.addLocalSession()
	ls.Term.shell = sh
	d.ensureLocalTab(ls.ID, ls.Title)
	if err := sh.Write([]byte("sleep 3\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !d.localSessionCommandRunning(ls) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !d.localSessionCommandRunning(ls) {
		t.Fatal("busy local shell was not detected")
	}
	if work := d.activeWork(); work.LocalCommands != 1 {
		t.Fatalf("active work = %+v, want one local command", work)
	}
	d.requestCloseTabs([]workTab{{ID: ls.ID, Kind: "local", HostID: ls.ID, Title: ls.Title}})
	if !d.confirm.Open || d.confirm.Title != "关闭本地终端" {
		t.Fatalf("busy local tab did not prompt: open=%v title=%q", d.confirm.Open, d.confirm.Title)
	}
	if len(d.tabs) != 1 {
		t.Fatalf("prompt closed the tab early: %d tabs", len(d.tabs))
	}
	d.confirm.Open = false
}

func TestQuitPromptForUsesPrecountedWork(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if started := d.promptQuitFor(activeWork{Connections: 2}, nil); !started {
		t.Fatal("precounted prompt did not start")
	}
	if !d.quitModal.Open || !strings.Contains(d.quitModal.Detail, "2 个连接正在使用") {
		t.Fatalf("prompt = %+v", d.quitModal)
	}
	d.quitModal.Open = false
	d.closePrompting.Store(false)
}

func TestQuitModalUsesSharedDialog(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.closePrompting.Store(true)
	d.quitModal = quitPromptState{
		Open:    true,
		Title:   "退出 Fletra？",
		Message: "还有正在使用的连接或运行中的任务。",
		Detail:  "1 个连接正在使用\n\n未保存的工作可能会丢失。",
	}
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-quit.png", tt)
	if err := clickT(d, tt, "取消"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	frameT(d, tt)
	if d.quitModal.Open || d.closePrompting.Load() {
		t.Fatalf("cancel left quit prompt open: open=%v prompting=%v", d.quitModal.Open, d.closePrompting.Load())
	}

	ran := 0
	d.closePrompting.Store(true)
	d.quitModal = quitPromptState{
		Open:    true,
		Title:   "退出 Fletra？",
		Message: "还有正在使用的连接或运行中的任务。",
		Detail:  "1 个连接正在使用\n\n未保存的工作可能会丢失。",
		Then:    func() { ran++ },
	}
	frameT(d, tt)
	if err := clickT(d, tt, "退出"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if ran != 1 || d.quitModal.Open || d.closePrompting.Load() {
		t.Fatalf("quit ran=%d open=%v prompting=%v", ran, d.quitModal.Open, d.closePrompting.Load())
	}
}
