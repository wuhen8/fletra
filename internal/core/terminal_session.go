package core

import (
	"encoding/base64"
	"errors"
)

// TerminalSession is the protocol-neutral terminal surface used by the host
// workspace. SSH, Telnet and serial sessions all expose the same small
// interface, so the UI does not need a protocol switch in its render loop.
type TerminalSession interface {
	ID() string
	Write([]byte) error
	Resize(cols, rows int) error
	HostID() string
	AttachOutput(fn func([]byte)) []byte
	SetClosed(fn func(string))
	Closed() bool
	Close()
}

// sshTerminal adapts the existing SSH shell to TerminalSession. Shell keeps
// its base64 API for the service layer and the existing tests.
type sshTerminal struct{ sh *Shell }

func (t *sshTerminal) ID() string              { return t.sh.ID }
func (t *sshTerminal) Write(data []byte) error { return t.sh.Write(data) }
func (t *sshTerminal) Resize(cols, rows int) error {
	return t.sh.Resize(cols, rows)
}
func (t *sshTerminal) HostID() string { return t.sh.HostID }
func (t *sshTerminal) AttachOutput(fn func([]byte)) []byte {
	raw := t.sh.AttachOutput(fn)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil
	}
	return data
}
func (t *sshTerminal) SetClosed(fn func(string)) { t.sh.SetClosed(fn) }
func (t *sshTerminal) Closed() bool              { return t.sh.Closed() }
func (t *sshTerminal) Close()                    { t.sh.Close() }

// unit tests construct term states directly with a tiny writer; this check
// keeps an accidental nil session from panicking.
var errTerminalClosed = errors.New(L("终端已关闭"))
