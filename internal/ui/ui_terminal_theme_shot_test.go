package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUITerminalThemeShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.TerminalTheme = "light"
	d.settings.TerminalFontSize = 15
	d.settings.TerminalLineHeight = 1.3
	d.settings.TerminalPadding = 8
	d.settings.TerminalCursorStyle = "bar"
	h := saveHost(t, d.app, HostInput{Name: "theme-test", Address: "127.0.0.1", Port: 22, Username: "deploy", AuthMode: AuthPassword})
	d.reloadHosts()
	d.leftCollapsed = true
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = stubTermWriter{}
	ts.emu.Write([]byte("\x1b[32mdeploy@theme-test\x1b[0m:\x1b[34m~\x1b[0m$ printf '中文宽字符对齐 abc 123'\r\n中文宽字符对齐 abc 123\r\ndeploy@theme-test:~$ "))
	d.status[h.ID] = "connected"
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	writeShot(t, "/tmp/ui-terminal-light.png", d.view, 1200, 760)
}
