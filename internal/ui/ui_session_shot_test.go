package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIMultiSessionShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = shotTermWriter{}
	d.terms[h.ID].emu.Write([]byte("deploy@prod-web-1:~$ git status --short\r\n M internal/session.go\r\n?? internal/session_test.go\r\n"))
	extraID := "host:" + h.ID + "#2"
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = shotTermWriter{}
	d.terms[extraID].emu.Write([]byte("deploy@prod-web-1:/var/log/nginx$ tail -f access.log\r\n10.0.0.21 - - \"GET /health HTTP/1.1\" 200 2\r\n10.0.0.22 - - \"GET /api/v1/status HTTP/1.1\" 200 41\r\n"))
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID
	d.openHostDoubleClick(h)

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-multi-session.png", tt)
}
