package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const (
	ptyKindOpen   = "open"
	ptyKindInput  = "input"
	ptyKindResize = "resize"
	ptyKindClose  = "close"
)

type ptySession struct {
	id     string
	term   gopty.Pty
	cmd    *gopty.Cmd
	client mqtt.Client

	mu      sync.Mutex
	lastSeq uint64
	seq     atomic.Uint64
	closed  atomic.Bool

	// in/out move keystrokes off the MQTT dispatch goroutine. A PTY whose
	// child stopped reading would otherwise park the paho router and stall
	// every status and command reply.
	in   chan []byte
	done chan struct{}

	closeOnce sync.Once
}

var ptyRegistry = struct {
	sync.Mutex
	m map[string]*ptySession
}{m: map[string]*ptySession{}}

// ptyRequestToken is identical to Fletra's agentPtyRequestToken. It binds the
// request fields into the already-signed Cmd string, so a broker cannot alter
// keystrokes or session parameters without invalidating the signature.
func ptyRequestToken(req CommandReq) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(req.Data)))
	return fmt.Sprintf("pty|%s|%s|%s|%d|%d|%d|%s",
		req.ID, req.Kind, req.Session, req.Seq, req.Cols, req.Rows, hex.EncodeToString(sum[:]))
}

func handlePtyRequest(client mqtt.Client, req CommandReq) {
	switch req.Kind {
	case ptyKindOpen:
		openPty(client, req)
	case ptyKindInput:
		writePty(req)
	case ptyKindResize:
		resizePty(req)
	case ptyKindClose:
		closePty(req)
	default:
		publishRes(client, CommandRes{
			ID: req.ID, Kind: "pty_error", Session: req.Session,
			Error: "unknown pty request", ExitCode: -1, Timestamp: time.Now().Unix(),
		})
	}
}

func validPtySession(v string) bool {
	if v == "" || len(v) > 80 {
		return false
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func openPty(client mqtt.Client, req CommandReq) {
	if !validPtySession(req.Session) {
		publishRes(client, CommandRes{
			ID: req.ID, Kind: "pty_open", Session: req.Session,
			Error: "invalid session id", ExitCode: -1, Timestamp: time.Now().Unix(),
		})
		return
	}
	ptyRegistry.Lock()
	if ptyRegistry.m[req.Session] != nil {
		ptyRegistry.Unlock()
		publishRes(client, CommandRes{
			ID: req.ID, Kind: "pty_open", Session: req.Session,
			Error: "session already exists", ExitCode: -1, Timestamp: time.Now().Unix(),
		})
		return
	}
	ptyRegistry.Unlock()

	term, err := gopty.New()
	if err != nil {
		publishRes(client, CommandRes{
			ID: req.ID, Kind: "pty_open", Session: req.Session,
			Error: "create pty: " + err.Error(), ExitCode: -1, Timestamp: time.Now().Unix(),
		})
		return
	}
	shell := ptyShellPath()
	cmd := term.Command(shell)
	cmd.Env = ptyEnv(shell)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if err := cmd.Start(); err != nil {
		_ = term.Close()
		publishRes(client, CommandRes{
			ID: req.ID, Kind: "pty_open", Session: req.Session,
			Error: "start shell: " + err.Error(), ExitCode: -1, Timestamp: time.Now().Unix(),
		})
		return
	}
	if req.Cols > 0 && req.Rows > 0 {
		_ = term.Resize(req.Cols, req.Rows)
	}
	s := &ptySession{
		id: req.Session, term: term, cmd: cmd, client: client,
		in: make(chan []byte, 256), done: make(chan struct{}),
	}
	ptyRegistry.Lock()
	ptyRegistry.m[req.Session] = s
	ptyRegistry.Unlock()

	// The client has already registered its session object, so output can
	// start flowing immediately after this response.
	publishRes(client, CommandRes{
		ID: req.ID, Kind: "pty_open", Session: req.Session,
		Output: "", ExitCode: 0, Timestamp: time.Now().Unix(),
	})
	go s.pump()
	go s.writeLoop()
}

// writeLoop applies queued keystrokes in order. It exits with the session, and
// a full queue drops new bytes instead of blocking the MQTT dispatcher.
func (s *ptySession) writeLoop() {
	for {
		select {
		case <-s.done:
			return
		case b := <-s.in:
			if _, err := s.term.Write(b); err != nil {
				return
			}
		}
	}
}

func (s *ptySession) pump() {
	buf := make([]byte, 16*1024)
	for {
		n, err := s.term.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			if pubErr := s.publishData(data); pubErr != nil {
				s.closeWithReason("发布终端输出失败: "+pubErr.Error(), false)
				return
			}
		}
		if err != nil {
			break
		}
	}
	reason := "终端已结束"
	if s.closed.Load() {
		reason = "终端已关闭"
	}
	if s.cmd != nil {
		if err := s.cmd.Wait(); err != nil {
			if s.closed.Load() {
				reason = "终端已关闭"
			} else {
				reason = "终端已结束: " + err.Error()
			}
		}
	}
	s.closeWithReason(reason, true)
}

func (s *ptySession) publishData(data []byte) error {
	if s.client == nil {
		return errors.New("mqtt client unavailable")
	}
	seq := s.seq.Add(1)
	return publishJSON(s.client, TopicPty, 1, PtyOutput{
		ID: GlobalClientID, Session: s.id, Seq: seq,
		Data: base64.StdEncoding.EncodeToString(data), Ts: time.Now().Unix(),
	})
}

func (s *ptySession) closeWithReason(reason string, notify bool) {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		ptyRegistry.Lock()
		if ptyRegistry.m[s.id] == s {
			delete(ptyRegistry.m, s.id)
		}
		ptyRegistry.Unlock()
		if notify && s.client != nil {
			_ = publishJSON(s.client, TopicPty, 1, PtyOutput{
				ID: GlobalClientID, Session: s.id, Closed: true,
				Error: reason, Ts: time.Now().Unix(),
			})
		}
		close(s.done)
		_ = s.term.Close()
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})
}

func writePty(req CommandReq) {
	s := ptyByID(req.Session)
	if s == nil || s.closed.Load() {
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return
	}
	if req.Seq != 0 && req.Seq != s.lastSeq+1 {
		return
	}
	select {
	case s.in <- data:
	default:
		// The shell is not draining its input; keep the newest bytes and let
		// the sequence number advance so the transport stays in step.
		log.Printf("[终端] 输入积压，已丢弃一帧 (session=%s)", s.id)
	}
	if req.Seq != 0 {
		s.lastSeq = req.Seq
	}
}

func resizePty(req CommandReq) {
	s := ptyByID(req.Session)
	if s == nil || s.closed.Load() || req.Cols < 2 || req.Rows < 2 {
		return
	}
	_ = s.term.Resize(req.Cols, req.Rows)
}

func closePty(req CommandReq) {
	if s := ptyByID(req.Session); s != nil {
		s.closeWithReason("终端已关闭", true)
	}
}

func ptyByID(id string) *ptySession {
	ptyRegistry.Lock()
	defer ptyRegistry.Unlock()
	return ptyRegistry.m[id]
}

func closeAllPty(reason string) {
	ptyRegistry.Lock()
	sessions := make([]*ptySession, 0, len(ptyRegistry.m))
	for _, s := range ptyRegistry.m {
		sessions = append(sessions, s)
	}
	ptyRegistry.Unlock()
	for _, s := range sessions {
		s.closeWithReason(reason, true)
	}
}

func ptyShellPath() string {
	if runtime.GOOS == "windows" {
		return "cmd.exe"
	}
	if shell := strings.TrimSpace(os.Getenv("SHELL")); shell != "" {
		if _, err := exec.LookPath(shell); err == nil {
			return shell
		}
		if info, err := os.Stat(shell); err == nil && !info.IsDir() {
			return shell
		}
	}
	for _, p := range []string{"/bin/zsh", "/bin/bash", "/bin/sh"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return "/bin/sh"
}

func ptyEnv(shell string) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+4)
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		switch key {
		case "TERM", "COLORTERM", "TERM_PROGRAM", "SHELL":
			continue
		}
		out = append(out, kv)
	}
	program := "Fletra Agent"
	return append(out,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM="+program,
		"SHELL="+shell,
	)
}

func publishRes(client mqtt.Client, res CommandRes) {
	if client == nil {
		return
	}
	_ = publishJSON(client, TopicRes, 1, res)
}

func publishJSON(client mqtt.Client, topic string, qos byte, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	token := client.Publish(topic, qos, false, payload)
	if !token.WaitTimeout(5 * time.Second) {
		return errors.New("mqtt publish timeout")
	}
	return token.Error()
}
