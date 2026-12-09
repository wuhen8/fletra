package ui

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// localSSHTarget is what a shell's ssh command says to connect to. It is a
// one-off target for the local terminal, not a reference to a saved host.
type localSSHTarget struct {
	Host      string
	User      string
	Port      int
	HasPort   bool
	KeyPath   string
	ProxyJump string
}

func (t localSSHTarget) display() string {
	host := t.Host
	if t.HasPort && t.Port != 22 {
		host = fmt.Sprintf("%s:%d", t.Host, t.Port)
	}
	if t.User != "" {
		return t.User + "@" + host
	}
	return host
}

func localSSHCommandWord(s string) bool {
	return path.Base(strings.TrimSpace(s)) == "ssh"
}

func parseLocalSSHCommand(line string) (localSSHTarget, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	i := 0
	for i < len(fields) {
		switch fields[i] {
		case "sudo", "command", "exec", "nohup", "time":
			i++
		default:
			goto command
		}
	}
command:
	if i >= len(fields) || !localSSHCommandWord(fields[i]) {
		return localSSHTarget{}, false
	}
	i++

	var out localSSHTarget
	var target string
	for i < len(fields) {
		arg := fields[i]
		if arg == "--" {
			i++
			if i < len(fields) {
				target = fields[i]
			}
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			target = arg
			break
		}
		if arg != "-p" && strings.HasPrefix(arg, "-p") && len(arg) > 2 {
			if n, err := strconv.Atoi(arg[2:]); err == nil && n > 0 && n <= 65535 {
				out.Port, out.HasPort = n, true
			}
			i++
			continue
		}
		if arg != "-l" && strings.HasPrefix(arg, "-l") && len(arg) > 2 {
			out.User = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		if arg != "-i" && strings.HasPrefix(arg, "-i") && len(arg) > 2 {
			out.KeyPath = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		if arg != "-J" && strings.HasPrefix(arg, "-J") && len(arg) > 2 {
			out.ProxyJump = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		switch arg {
		case "-p":
			i++
			if i >= len(fields) {
				return localSSHTarget{}, false
			}
			if n, err := strconv.Atoi(fields[i]); err == nil && n > 0 && n <= 65535 {
				out.Port, out.HasPort = n, true
			}
		case "-l":
			i++
			if i >= len(fields) {
				return localSSHTarget{}, false
			}
			out.User = strings.TrimSpace(fields[i])
		case "-i":
			i++
			if i >= len(fields) {
				return localSSHTarget{}, false
			}
			out.KeyPath = strings.TrimSpace(fields[i])
		case "-J":
			i++
			if i >= len(fields) {
				return localSSHTarget{}, false
			}
			out.ProxyJump = strings.TrimSpace(fields[i])
		case "-o":
			i++
			if i >= len(fields) {
				return localSSHTarget{}, false
			}
			applyLocalSSHOption(&out, fields[i])
		default:
			if strings.HasPrefix(arg, "-o") && len(arg) > 2 {
				applyLocalSSHOption(&out, arg[2:])
			} else if localSSHOptionTakesValue(arg) {
				i++
				if i >= len(fields) {
					return localSSHTarget{}, false
				}
			}
		}
		i++
	}
	if target == "" {
		return localSSHTarget{}, false
	}
	if strings.HasPrefix(target, "ssh://") {
		target = strings.TrimPrefix(target, "ssh://")
		if at := strings.LastIndex(target, "@"); at >= 0 {
			if out.User == "" {
				out.User = target[:at]
			}
			target = target[at+1:]
		}
		if host, port, ok := splitLocalSSHHostPort(target); ok {
			target = host
			out.Port, out.HasPort = port, true
		}
	} else if at := strings.LastIndex(target, "@"); at >= 0 {
		if out.User == "" {
			out.User = target[:at]
		}
		target = target[at+1:]
	} else if host, port, ok := splitLocalSSHHostPort(target); ok {
		target = host
		out.Port, out.HasPort = port, true
	}
	target = strings.Trim(strings.TrimSpace(target), "[]\"'")
	if target == "" || strings.ContainsAny(target, " \t") {
		return localSSHTarget{}, false
	}
	out.Host = target
	return out, true
}

func applyLocalSSHOption(out *localSSHTarget, option string) {
	key, value, ok := strings.Cut(option, "=")
	if !ok {
		return
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "user":
		out.User = strings.TrimSpace(value)
	case "port":
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 && n <= 65535 {
			out.Port, out.HasPort = n, true
		}
	case "identityfile":
		out.KeyPath = strings.TrimSpace(value)
	case "proxyjump":
		out.ProxyJump = strings.TrimSpace(value)
	}
}

func localSSHOptionTakesValue(arg string) bool {
	switch arg {
	case "-o", "-i", "-J", "-F", "-L", "-R", "-D", "-W", "-b", "-c",
		"-e", "-m", "-O", "-Q", "-S", "-w", "-E", "-I", "-Y":
		return true
	}
	return false
}

func splitLocalSSHHostPort(s string) (string, int, bool) {
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return s, 0, false
		}
		host := s[1:end]
		if len(s) == end+1 {
			return host, 0, false
		}
		if s[end+1] != ':' {
			return s, 0, false
		}
		port, err := strconv.Atoi(s[end+2:])
		if err != nil || port < 1 || port > 65535 {
			return s, 0, false
		}
		return host, port, true
	}
	if strings.Count(s, ":") != 1 {
		return s, 0, false
	}
	host, portText, ok := strings.Cut(s, ":")
	if !ok || host == "" {
		return s, 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return s, 0, false
	}
	return host, port, true
}

func isLocalExitCommand(line string) bool {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "exit", "logout":
		return true
	}
	return false
}

func (d *desk) localBoundHost(ls *localSession) (HostSummary, bool) {
	if ls == nil || ls.HostID == "" {
		return HostSummary{}, false
	}
	h, ok := d.host(ls.HostID)
	if !ok || !hostproto.IsSSH(h.Protocol) {
		return HostSummary{}, false
	}
	return h, true
}

func (d *desk) isTempHost(id string) bool {
	return d.app != nil && d.app.Store != nil && d.app.Store.IsTempHost(id)
}

func (d *desk) tempTargetWaiting(h HostSummary) bool {
	return d.isTempHost(h.ID) && d.app.Store.TempControl(h.ID) == ""
}

// applyLocalSSHCommand turns a typed ssh command into an in-memory target
// for this local terminal. The target never enters the saved host list and
// goes away with the session.
func (d *desk) applyLocalSSHCommand(ls *localSession, line string) {
	if ls == nil {
		return
	}
	if isLocalExitCommand(line) {
		d.clearLocalTarget(ls)
		return
	}
	target, ok := parseLocalSSHCommand(line)
	if !ok {
		return
	}
	h := d.buildTempHost(ls, target)
	id := h.ID
	if cur, ok := d.host(ls.HostID); ok && d.isTempHost(ls.HostID) && cur.Address == h.Address && cur.Port == h.Port && cur.Username == h.Username {
		d.openLocalSidePanel(ls, cur)
		d.watchLocalControl(ls, cur.ID)
		return
	}
	d.clearLocalTarget(ls)
	d.app.Store.SetTempHost(h, "")
	ls.HostID = id
	ls.InputLine = ""
	ls.Title = L("本地 SSH") + " · " + target.display()
	d.ensureLocalTab(ls.ID, ls.Title)
	cur, _ := d.host(id)
	d.openLocalSidePanel(ls, cur)
	d.watchLocalControl(ls, id)
}

// watchLocalControl waits for the ssh command to create its OpenSSH control
// socket, then loads SFTP through that already-authenticated connection.
func (d *desk) watchLocalControl(ls *localSession, hostID string) {
	if ls == nil || ls.Control == nil || hostID == "" {
		return
	}
	ctrl := ls.Control
	go func() {
		defer d.recoverBackground("ui_local_ssh")
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		socket, err := ctrl.WaitSocket(ctx)
		if err != nil || socket == "" {
			return
		}
		d.update(func() {
			if ls.HostID != hostID {
				return
			}
			d.app.Store.SetTempControl(hostID, socket)
			d.filesLoaded = false
			if d.sidePanel == sidePanelFiles {
				d.loadFiles(hostID, d.filesDir)
			}
		})
	}()
}

func (d *desk) buildTempHost(ls *localSession, target localSSHTarget) HostConfig {
	port := target.Port
	if !target.HasPort || port == 0 {
		port = 22
	}
	user := strings.TrimSpace(target.User)
	if user == "" {
		user = localSSHUser()
	}
	keyPath := strings.TrimSpace(target.KeyPath)
	if keyPath != "" {
		keyPath = expandHome(keyPath)
	}
	now := time.Now()
	return HostConfig{
		ID:        "local-temp:" + ls.ID,
		Name:      target.display(),
		Protocol:  ProtocolSSH,
		Address:   target.Host,
		Port:      port,
		Username:  user,
		AuthMode:  AuthAuto,
		KeyPath:   keyPath,
		ProxyJump: target.ProxyJump,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func (d *desk) openLocalSidePanel(ls *localSession, h HostSummary) {
	if ls == nil || h.ID == "" {
		return
	}
	// A new ssh command means a new SFTP session: show the file panel even
	// if the previous target was showing host stats.
	d.sidePanel = sidePanelFiles
	d.resetFilePanelForHost(h.ID)
	if d.tempTargetWaiting(h) {
		return
	}
	switch d.sidePanel {
	case sidePanelFiles:
		d.loadFiles(h.ID, d.filesDir)
	case sidePanelStats:
		d.loadHostStats(h, true)
	}
}

// clearLocalTarget drops the one-off target of a local terminal, its side
// panel data and any SSH connection opened for SFTP or stats.
func (d *desk) clearLocalTarget(ls *localSession) {
	if ls == nil || ls.HostID == "" {
		return
	}
	id := ls.HostID
	ls.HostID = ""
	ls.InputLine = ""
	ls.Title = L("本地终端")
	for i := range d.tabs {
		if d.tabs[i].ID == ls.ID {
			d.tabs[i].Title = ls.Title
			break
		}
	}
	if !d.isTempHost(id) {
		return
	}
	if d.app != nil && d.app.Hub != nil {
		d.app.Hub.ForceDisconnect(id)
	}
	d.app.Store.RemoveTempHost(id)
	delete(d.hostStats, id)
	delete(d.status, id)
	delete(d.connInfo, id)
	d.dropFilePanel(id)
	if d.sidePanel == sidePanelFiles || d.sidePanel == sidePanelStats {
		d.closeSidePanel()
	}
}

func (d *desk) unbindLocalHost(ls *localSession) {
	d.clearLocalTarget(ls)
}

// trackLocalCommand keeps a small line buffer for detecting an ssh command.
// Shell line editing can desynchronize it; any cursor/history key clears the
// buffer so it will not bind to a stale or guessed command.
func trackLocalCommand(ls *localSession, ev ui.InputEvent) (string, bool) {
	switch ev.Kind {
	case ui.InputText:
		if ev.Mods&(ui.Ctrl|ui.Super) == 0 {
			ls.InputLine += ev.Text
		}
	case ui.InputKeyDown:
		if ev.Mods&ui.Ctrl != 0 {
			switch ev.Key {
			case ui.KeyC, ui.KeyD, ui.KeyU, ui.KeyW, ui.KeyL:
				ls.InputLine = ""
			}
			return "", false
		}
		switch ev.Key {
		case ui.KeyEnter:
			line := strings.TrimSpace(ls.InputLine)
			ls.InputLine = ""
			return line, true
		case ui.KeyBackspace:
			runes := []rune(ls.InputLine)
			if len(runes) > 0 {
				ls.InputLine = string(runes[:len(runes)-1])
			}
		case ui.KeyTab, ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight,
			ui.KeyHome, ui.KeyEnd, ui.KeyDelete, ui.KeyEscape:
			ls.InputLine = ""
		}
	}
	return "", false
}

func (d *desk) localTerminalInput(c *ui.Context, ls *localSession, ts *termState, ev ui.InputEvent) {
	line, submitted := trackLocalCommand(ls, ev)
	d.terminalInput(c, ts, ev)
	if submitted && line != "" {
		d.applyLocalSSHCommand(ls, line)
	}
}
