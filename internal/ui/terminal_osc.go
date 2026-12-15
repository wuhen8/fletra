package ui

import (
	"encoding/base64"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// termOSCScanner extracts the OSC strings the VT emulator does not surface:
// window title, working directory, notifications, clipboard writes and shell
// integration marks. It runs alongside the emulator on the UI thread.
type termOSCScanner struct {
	state int // 0 idle, 1 after ESC, 2 inside OSC, 3 after ESC inside OSC
	buf   []byte
	drop  bool
}

const (
	termOSCIdle = iota
	termOSCEsc
	termOSCBody
	termOSCEscInBody
)

func (o *termOSCScanner) reset() {
	o.state = termOSCIdle
	o.buf = o.buf[:0]
	o.drop = false
}

func (o *termOSCScanner) scan(p []byte, handle func(code int, payload string)) {
	for _, b := range p {
		switch o.state {
		case termOSCIdle:
			if b == 0x1b {
				o.state = termOSCEsc
			}
		case termOSCEsc:
			if b == ']' {
				o.state = termOSCBody
				o.buf = o.buf[:0]
				o.drop = false
			} else if b != 0x1b {
				o.state = termOSCIdle
			}
		case termOSCBody:
			switch b {
			case 0x07:
				o.dispatch(handle)
			case 0x1b:
				o.state = termOSCEscInBody
			default:
				if !o.drop {
					if len(o.buf) >= 128*1024 {
						o.drop = true
						o.buf = o.buf[:0]
					} else {
						o.buf = append(o.buf, b)
					}
				}
			}
		case termOSCEscInBody:
			if b == '\\' {
				o.dispatch(handle)
			} else {
				if !o.drop && len(o.buf) < 128*1024 {
					o.buf = append(o.buf, 0x1b, b)
				}
				o.state = termOSCBody
			}
		}
	}
}

func (o *termOSCScanner) dispatch(handle func(code int, payload string)) {
	if !o.drop && len(o.buf) > 0 {
		code, payload := 0, string(o.buf)
		if i := strings.IndexByte(payload, ';'); i >= 0 {
			code = atoiSafe(payload[:i])
			payload = payload[i+1:]
		} else {
			code = atoiSafe(payload)
			payload = ""
		}
		handle(code, payload)
	}
	o.state = termOSCIdle
	o.buf = o.buf[:0]
	o.drop = false
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0
		}
	}
	return n
}

// termPromptMark is one OSC 133 prompt start, addressed by absolute buffer
// line so it stays valid as output scrolls into history.
type termPromptMark struct {
	line int

	// B ends the prompt and C starts the command. D records the exit status
	// of the command that started at C.
	promptEndLine int
	promptEndCol  int
	commandLine   int
	exit          int
	hasExit       bool
}

func (ts *termState) setTitle(raw string) {
	title := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, raw)
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > 120 {
		runes := []rune(title)
		title = string(runes[:120])
	}
	ts.title = title
}

func (ts *termState) setCwd(payload string) {
	u, err := url.Parse(payload)
	if err != nil || u.Scheme != "file" {
		return
	}
	p := u.Path
	if p == "" || !strings.HasPrefix(p, "/") {
		return
	}
	if p == ts.cwd {
		return
	}
	ts.cwd = p
	if ts.onCwd != nil {
		ts.onCwd(p)
	}
}

func (ts *termState) handleNotify(payload string) {
	if strings.HasPrefix(payload, "4;") {
		fields := strings.Split(payload, ";")
		if len(fields) >= 2 {
			state := atoiSafe(fields[1])
			pct := -1
			if len(fields) >= 3 {
				pct = atoiSafe(fields[2])
			}
			if state == 0 {
				pct = -1
			}
			ts.progressState, ts.progressPct = state, pct
		}
		return
	}
	msg := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, payload)
	msg = strings.TrimSpace(msg)
	if utf8.RuneCountInString(msg) > 200 {
		msg = string([]rune(msg)[:200])
	}
	if msg != "" && ts.onNotify != nil {
		ts.onNotify(msg)
	}
}

// handleNotify777 is urxvt's notify extension: 777;notify;title;body.
func (ts *termState) handleNotify777(payload string) {
	parts := strings.SplitN(payload, ";", 3)
	if len(parts) < 2 || parts[0] != "notify" {
		return
	}
	title, body := parts[1], ""
	if len(parts) == 3 {
		body = parts[2]
	}
	ts.notifyText(title, body)
}

type termNotification struct {
	ID          string
	Title, Body string
	Urgency     int
	Actions     []string
}

type kittyNote struct {
	id          string
	title, body string
	urgency     int
	actions     []string
	done        bool
}

// handleNotify99 is kitty's chunked notification protocol. Only text payloads
// are used; actions, icons and close requests are ignored.
func (ts *termState) handleNotify99(payload string) {
	sep := strings.IndexByte(payload, ';')
	if sep < 0 {
		return
	}
	header := payload[:sep]
	text := payload[sep+1:]
	var id, part string
	var actions []string
	urgency := 0
	done, body, encoded := true, false, false
	for _, field := range strings.Split(header, ":") {
		key, value, ok := strings.Cut(field, "=")
		if !ok || len(key) != 1 {
			continue
		}
		switch key[0] {
		case 'i':
			id = value
		case 'd':
			done = value != "0"
		case 'p':
			if value != "title" && value != "body" {
				return
			}
			part, body = value, value == "body"
		case 'e':
			encoded = value == "1"
		case 'u':
			if n := atoiSafe(value); n >= 0 && n <= 2 {
				urgency = n
			}
		case 'a':
			for _, action := range strings.Split(value, ",") {
				action = strings.TrimSpace(action)
				if action != "" {
					actions = append(actions, action)
				}
			}
		}
	}
	if encoded {
		raw, err := base64.StdEncoding.DecodeString(text)
		if err != nil || !utf8.Valid(raw) {
			return
		}
		text = string(raw)
	}
	_ = part
	idx := -1
	for i := range ts.notePending {
		if ts.notePending[i].id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		if len(ts.notePending) >= 4 {
			ts.notePending = ts.notePending[1:]
		}
		ts.notePending = append(ts.notePending, kittyNote{id: id})
		idx = len(ts.notePending) - 1
	}
	n := &ts.notePending[idx]
	n.urgency = urgency
	if len(actions) > 0 {
		n.actions = append([]string(nil), actions...)
	}
	limit := 200
	target := &n.title
	if body {
		limit, target = 1000, &n.body
	}
	if room := limit*2 - len(*target); room > 0 {
		if len(text) > room {
			text = text[:room]
		}
		*target += text
	}
	n.done = done
	if !done {
		return
	}
	title, bodyText := n.title, n.body
	ts.notePending = append(ts.notePending[:idx], ts.notePending[idx+1:]...)
	ts.notifyTextMeta(n.id, title, bodyText, n.urgency, n.actions)
}

func (ts *termState) notifyText(title, body string) {
	ts.notifyTextMeta("", title, body, 0, nil)
}

func (ts *termState) notifyTextMeta(id, title, body string, urgency int, actions []string) {
	clean := func(v string, limit int) string {
		v = strings.ToValidUTF8(v, "")
		v = strings.Map(func(r rune) rune {
			if r == '\n' || r == '\t' {
				return ' '
			}
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
				return -1
			}
			return r
		}, v)
		v = strings.TrimSpace(v)
		if len(v) > limit {
			v = strings.ToValidUTF8(v[:limit], "")
		}
		return v
	}
	title, body = clean(title, 200), clean(body, 1000)
	msg := body
	if title != "" && body != "" {
		msg = title + "：" + body
	} else if title != "" {
		msg = title
	}
	if msg == "" {
		return
	}
	if ts.onNotifyMeta != nil {
		ts.onNotifyMeta(termNotification{ID: id, Title: title, Body: body, Urgency: urgency, Actions: actions})
	} else if ts.onNotify != nil {
		ts.onNotify(msg)
	}
}

// handleClipboard implements OSC 52 writes only. Reads ("52;c;?") are
// refused: letting a remote program read the local clipboard is a
// well-known exfiltration path.
func (ts *termState) handleClipboard(payload string) {
	sel, data := "", payload
	if i := strings.IndexByte(payload, ';'); i >= 0 {
		sel, data = payload[:i], payload[i+1:]
	}
	_ = sel
	if data == "" || data == "?" || len(data) > 400*1024 {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(data)
	}
	if err != nil || len(raw) == 0 {
		return
	}
	if ts.onClipboard != nil {
		ts.onClipboard(string(raw))
	}
}

func (ts *termState) handlePromptMark(payload string) {
	if payload == "" || ts.emu == nil || ts.emu.IsAltScreen() {
		return
	}
	pos := ts.emu.CursorPosition()
	line := ts.screenHistory() + pos.Y
	switch payload[0] {
	case 'A':
		if n := len(ts.prompts); n > 0 && ts.prompts[n-1].line == line && !ts.prompts[n-1].hasExit {
			return
		}
		ts.prompts = append(ts.prompts, termPromptMark{line: line, promptEndLine: -1, commandLine: -1, exit: -1})
		if len(ts.prompts) > 500 {
			ts.prompts = ts.prompts[len(ts.prompts)-500:]
		}
	case 'B':
		if n := len(ts.prompts); n > 0 {
			ts.prompts[n-1].promptEndLine, ts.prompts[n-1].promptEndCol = line, pos.X
		}
	case 'C':
		if n := len(ts.prompts); n > 0 {
			ts.prompts[n-1].commandLine = line
		}
	case 'D':
		if n := len(ts.prompts); n > 0 {
			mark := &ts.prompts[n-1]
			code := -1
			if rest := payload[1:]; strings.HasPrefix(rest, ";") {
				if v := atoiSafe(strings.SplitN(rest[1:], ";", 2)[0]); v >= 0 {
					code = v
				}
			}
			mark.exit, mark.hasExit = code, true
			ts.lastCommandExit = code
		}
	}
}

// jumpPrompt scrolls so the previous (dir<0) or next prompt sits at the top
// of the viewport. It mirrors the shell-integration jumps of iTerm2 and
// Windows Terminal, without needing a scrollbar.
func (ts *termState) jumpPrompt(dir int) bool {
	if ts.emu == nil || ts.emu.IsAltScreen() {
		return false
	}
	hist := ts.screenHistory()
	if hist == 0 || len(ts.prompts) == 0 {
		return false
	}
	cur := hist - ts.scroll + ts.emu.CursorPosition().Y
	target := -1
	if dir < 0 {
		for i := len(ts.prompts) - 1; i >= 0; i-- {
			if ts.prompts[i].line < cur {
				target = ts.prompts[i].line
				break
			}
		}
	} else {
		for i := 0; i < len(ts.prompts); i++ {
			if ts.prompts[i].line > cur {
				target = ts.prompts[i].line
				break
			}
		}
	}
	if target < 0 {
		return false
	}
	ts.scroll = hist - target
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	if ts.scroll > hist {
		ts.scroll = hist
	}
	return true
}

// bindTerm connects a terminal to desk-level affordances: OSC 52 clipboard
// writes, OSC 9 notifications and OSC 7 directory tracking.
func (d *desk) bindTerm(ts *termState) {
	if ts == nil {
		return
	}
	// feed runs on the UI thread, and the platform clipboard write must hop
	// to the main loop itself; doing that inline would deadlock.
	ts.onClipboard = func(text string) { go d.writeClipboard(text) }
	ts.onNotify = func(msg string) { d.toast(msg) }
	// A jammed input queue drops keystrokes; say so once per jam instead of
	// leaving the user with a keyboard that silently ate the keys.
	ts.onBacklog = func(err error) {
		msg := err.Error()
		d.update(func() { d.toastErr(msg) })
	}
	ts.onNotifyMeta = func(n termNotification) {
		msg := n.Body
		if n.Title != "" && n.Body != "" {
			msg = n.Title + "：" + n.Body
		} else if n.Title != "" {
			msg = n.Title
		}
		if n.Urgency >= 2 {
			d.toastErr(msg)
		} else {
			d.toast(msg)
		}
		report, focus := false, false
		for _, action := range n.Actions {
			switch action {
			case "report":
				report = true
			case "focus":
				focus = true
			}
		}
		if report || focus {
			d.noticeAction = L("回应")
			d.noticeActionFn = func() {
				if report {
					ts.reportNotificationClick(n.ID)
				}
				if focus && d.win != nil {
					d.win.Show()
					d.win.Focus()
				}
			}
		}
	}
	ts.onCwd = func(p string) { d.followTermCwd(ts, p) }
}

// followTermCwd points the file drawer at the directory the shell just
// reported, the way MobaXterm's SFTP pane follows cd. It only acts while the
// drawer already shows this exact session, so it never opens SFTP by itself
// or fights a user browsing another host.
func (d *desk) followTermCwd(ts *termState, dir string) {
	if d.sidePanel != sidePanelFiles || ts == nil || ts.connKey == "" {
		return
	}
	if d.filesKey != ts.connKey || d.filesHost == "" || d.filesLoading {
		return
	}
	if d.filesDir != "" && path.Clean(d.filesDir) == path.Clean(dir) {
		return
	}
	d.loadFiles(d.filesHost, dir)
}
