package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHostEditorShowsProxyCommand(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.HasText("代理命令（ProxyCommand，可选）") || !tt.HasText("启用这条代理命令") {
		t.Fatalf("proxy command field missing: %q", tt.Texts())
	}
}

func TestProxyCommandSaveAndClear(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	hosts := NewHosts(d.app)
	got, err := hosts.Save(HostInput{
		Name: "proxy-save", Address: "10.0.0.30", Port: 22, Username: "deploy",
		AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
		ProxyCommand: "nc %h %p", ProxyCommandEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ProxyCommand != "nc %h %p" || !got.ProxyCommandEnabled {
		t.Fatalf("saved summary = %+v", got)
	}
	got, err = hosts.Save(HostInput{
		ID: got.ID, Name: got.Name, Address: got.Address, Port: got.Port,
		Username: got.Username, AuthMode: AuthPassword,
		ProxyCommand: "", ProxyCommandEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ProxyCommand != "" || got.ProxyCommandEnabled {
		t.Fatalf("clearing command left it enabled: %+v", got)
	}
}
