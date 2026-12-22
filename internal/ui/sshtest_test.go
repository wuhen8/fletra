package ui

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/textenc"
)

// TestMain doubles as a TCP relay when the test binary runs as a
// ProxyCommand child. No test output is written in that mode.
func TestMain(m *testing.M) {
	if addr := os.Getenv("FLETRA_UI_PROXY_HELPER"); addr != "" {
		runUIProxyCommandHelper(addr)
		return
	}
	// Tests assert the exact bytes a key event produces right after the call,
	// so terminal writes run inline instead of on the per-terminal goroutine.
	terminalInputInline = true
	os.Exit(m.Run())
}

func runUIProxyCommandHelper(addr string) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		os.Exit(1)
	}
	defer conn.Close()
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		_ = conn.Close()
	}()
	_, _ = io.Copy(os.Stdout, conn)
}

type testSSH struct {
	suLog        string
	t            *testing.T
	root         string
	password     string
	listener     net.Listener
	signer       ssh.Signer
	mu           sync.Mutex
	authorized   []ssh.PublicKey
	caKeys       []ssh.PublicKey
	winCols      int
	winRows      int
	pubkeyAlgos  []string
	wg           sync.WaitGroup
	quiet        bool
	fastExec     bool
	readOnlySFTP bool
	binDir       string
}

func startTestSSH(t *testing.T, password string) *testSSH {
	return startTestSSHQuiet(t, password, false)
}

func startTestSSHQuiet(t *testing.T, password string, quiet bool) *testSSH {
	return startTestSSHMode(t, password, quiet, false)
}

// startTestSSHFast skips spawning a shell for exec requests. It is only for
// load tests that measure the client-side scheduler and SSH/SFTP overhead.
func startTestSSHFast(t *testing.T, password string) *testSSH {
	return startTestSSHMode(t, password, true, true)
}

func startTestSSHMode(t *testing.T, password string, quiet, fastExec bool) *testSSH {
	t.Helper()
	root := t.TempDir()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &testSSH{t: t, root: root, password: password, listener: ln, signer: signer, quiet: quiet, fastExec: fastExec, binDir: binDir}
	go s.accept()
	t.Cleanup(func() {
		_ = ln.Close()
		s.wg.Wait()
	})
	return s
}

func (s *testSSH) logf(format string, args ...any) {
	if s.quiet {
		return
	}
	s.t.Logf(format, args...)
}

func (s *testSSH) port() int { return s.listener.Addr().(*net.TCPAddr).Port }

func (s *testSSH) commandEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if !strings.HasPrefix(item, "PATH=") {
			out = append(out, item)
		}
	}
	return append(out, "PATH="+s.binDir+":"+os.Getenv("PATH"))
}

// installSu puts a fake su on PATH. It proves the client feeds the saved
// root password on stdin and runs the command only after su accepts it.
func (s *testSSH) installSu(password string) {
	body := "#!/bin/sh\n" +
		"if [ \"$1\" = \"-\" ]; then shift; fi\n" +
		"if [ \"$1\" = \"root\" ]; then shift; fi\n" +
		"if [ \"$1\" = \"-c\" ]; then shift; fi\n" +
		"printf 'Password: ' >&2\n" +
		"IFS= read -r pw || exit 1\n" +
		suLogLine(s.suLog) +
		"case \"$1\" in chown\\ *) exit 0;; esac\n" +
		"if [ \"$pw\" != " + shellQuote(password) + " ]; then printf 'su: Authentication failure\\n' >&2; exit 1; fi\n" +
		"exec /bin/sh -c \"$1\"\n"
	path := filepath.Join(s.binDir, "su")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func suLogLine(path string) string {
	if path == "" {
		return ""
	}
	return "printf '%s\\n' \"$1\" >> " + shellQuote(path) + "\n"
}

func (s *testSSH) authorize(key ssh.PublicKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authorized = append(s.authorized, key)
}

func (s *testSSH) authorizeCA(key ssh.PublicKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.caKeys = append(s.caKeys, key)
}

func (s *testSSH) setPubkeyAlgos(algos []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pubkeyAlgos = append([]string(nil), algos...)
}

func (s *testSSH) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(conn)
		}()
	}
}

func (s *testSSH) handle(conn net.Conn) {
	defer conn.Close()
	s.mu.Lock()
	pubkeyAlgos := append([]string(nil), s.pubkeyAlgos...)
	s.mu.Unlock()
	cfg := &ssh.ServerConfig{
		PublicKeyAuthAlgorithms: pubkeyAlgos,
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if s.password != "" && subtle.ConstantTimeCompare(password, []byte(s.password)) == 1 {
				return nil, nil
			}
			return nil, fmt.Errorf("密码错误")
		},
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			for _, k := range s.authorized {
				if bytes.Equal(k.Marshal(), key.Marshal()) {
					return nil, nil
				}
			}
			if cert, ok := key.(*ssh.Certificate); ok {
				checker := &ssh.CertChecker{IsUserAuthority: func(auth ssh.PublicKey) bool {
					for _, ca := range s.caKeys {
						if bytes.Equal(ca.Marshal(), auth.Marshal()) {
							return true
						}
					}
					return false
				}}
				if err := checker.CheckCert(meta.User(), cert); err == nil {
					return nil, nil
				}
			}
			return nil, fmt.Errorf("未知密钥")
		},
	}
	cfg.AddHostKey(s.signer)
	serverConn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go ssh.DiscardRequests(reqs)
	for newChannel := range chans {
		if newChannel.ChannelType() != "session" {
			if newChannel.ChannelType() == "direct-tcpip" {
				s.wg.Add(1)
				go func() {
					defer s.wg.Done()
					s.handleDirectTCPIP(newChannel)
				}()
				continue
			}
			_ = newChannel.Reject(ssh.UnknownChannelType, "只支持 session 和 direct-tcpip")
			continue
		}
		ch, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handleSession(ch, requests)
		}()
	}
}

func (s *testSSH) handleDirectTCPIP(newChannel ssh.NewChannel) {
	var req struct {
		Host     string
		Port     uint32
		OriginIP string
		Origin   uint32
	}
	if err := ssh.Unmarshal(newChannel.ExtraData(), &req); err != nil {
		_ = newChannel.Reject(ssh.Prohibited, "bad direct-tcpip payload")
		return
	}
	ch, requests, err := newChannel.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	go ssh.DiscardRequests(requests)
	target, err := net.Dial("tcp", net.JoinHostPort(req.Host, fmt.Sprint(req.Port)))
	if err != nil {
		return
	}
	defer target.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(target, ch)
		_ = target.Close()
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(ch, target)
		_ = target.Close()
		_ = ch.Close()
		done <- struct{}{}
	}()
	<-done
	<-done
}

func (s *testSSH) handleSession(ch ssh.Channel, requests <-chan *ssh.Request) {
	defer ch.Close()
	for req := range requests {
		switch req.Type {
		case "pty-req", "env":
			_ = req.Reply(true, nil)
		case "window-change":
			if len(req.Payload) >= 8 {
				s.mu.Lock()
				s.winCols = int(binary.BigEndian.Uint32(req.Payload[0:4]))
				s.winRows = int(binary.BigEndian.Uint32(req.Payload[4:8]))
				s.mu.Unlock()
			}
			_ = req.Reply(true, nil)
		case "shell":
			_ = req.Reply(true, nil)
			cmd := exec.Command("/bin/sh")
			cmd.Dir = s.root
			cmd.Env = s.commandEnv()
			cmd.Stdin = ch
			cmd.Stdout = ch
			cmd.Stderr = ch
			if err := cmd.Start(); err != nil {
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				_ = cmd.Wait()
				_ = ch.Close()
			}()
		case "exec":
			command := requestString(req.Payload)
			s.logf("exec request: %q", command)
			_ = req.Reply(true, nil)
			if s.fastExec {
				_, _ = ch.Write([]byte("perf-ok\n"))
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				return
			}
			cmd := exec.Command("/bin/sh", "-c", command)
			cmd.Dir = s.root
			cmd.Env = s.commandEnv()
			cmd.Stdin = ch
			cmd.Stdout = ch
			cmd.Stderr = ch
			status := 0
			if err := cmd.Run(); err != nil {
				s.logf("exec error: %v", err)
				if exitErr, ok := err.(*exec.ExitError); ok {
					status = exitErr.ExitCode()
				} else {
					status = 1
				}
			}
			s.logf("exec status: %d", status)
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(status)}))
			return
		case "subsystem":
			s.logf("subsystem request: %q", requestString(req.Payload))
			if requestString(req.Payload) == "sftp" {
				_ = req.Reply(true, nil)
				opts := []sftp.ServerOption{sftp.WithServerWorkingDirectory(s.root)}
				if s.readOnlySFTP {
					opts = append(opts, sftp.ReadOnly())
				}
				srv, err := sftp.NewServer(ch, opts...)
				if err != nil {
					s.logf("sftp server: %v", err)
				} else {
					err := srv.Serve()
					s.logf("sftp serve: %v", err)
				}
				return
			}
			_ = req.Reply(false, nil)
		default:
			_ = req.Reply(false, nil)
		}
	}
}

type testDefaultCredentialInput struct {
	Username        string
	KeyPath         string
	Password        string
	PasswordChanged bool
}

func saveTestDefaultCredential(t *testing.T, app *App, in testDefaultCredentialInput) CredentialConfig {
	t.Helper()
	authMode := AuthAuto
	switch {
	case in.KeyPath != "" && in.Password == "":
		authMode = AuthKey
	case in.KeyPath == "" && in.Password != "":
		authMode = AuthPassword
	}
	cred := CredentialConfig{
		ID: newCredentialID(), Name: "测试默认凭据", Username: in.Username,
		AuthMode: authMode, KeyPath: in.KeyPath,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := app.Store.UpsertCredential(cred); err != nil {
		t.Fatal(err)
	}
	if in.PasswordChanged && in.Password != "" {
		if err := app.Store.Vault().Set(credentialPasswordKey(cred.ID), in.Password); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.Store.SetDefaultCredential(cred.ID); err != nil {
		t.Fatal(err)
	}
	return cred
}

func autoHostKeyPrompt(context.Context, string, string, string) (HostKeyDecision, error) {
	return HostKeyDecisionSave, nil
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.Hub.SetHostKeyPrompt(autoHostKeyPrompt)
	t.Cleanup(app.Close)
	return app
}

func saveHost(t *testing.T, app *App, in HostInput) HostSummary {
	t.Helper()
	h, err := NewHosts(app).Save(in)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func makeKeyFile(t *testing.T, dir string) (string, ssh.PublicKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "fletra-test")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return keyPath, signer.PublicKey()
}

func makeRSAKeyFile(t *testing.T, dir string) (string, ssh.PublicKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "fletra-rsa")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "id_rsa")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return keyPath, signer.PublicKey()
}
func TestRSAKeyUsesSHA2(t *testing.T) {
	srv := startTestSSH(t, "")
	srv.setPubkeyAlgos([]string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512})
	keyPath, pub := makeRSAKeyFile(t, t.TempDir())
	srv.authorize(pub)
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester"})
	host := saveHost(t, app, HostInput{
		Name: "rsa", Address: "127.0.0.1", Port: srv.port(), AuthMode: AuthKey, KeyPath: keyPath,
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("rsa key connect failed: %s", res.Error)
	}
}

func TestDefaultPasswordLogin(t *testing.T) {
	srv := startTestSSH(t, "s3cret")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username:        "tester",
		Password:        "s3cret",
		PasswordChanged: true,
	})
	host := saveHost(t, app, HostInput{Name: "web-1", Address: "127.0.0.1", Port: srv.port()})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("connect failed: %s", res.Error)
	}
	if res.Auth != "password" || res.AuthSource != "credential" {
		t.Fatalf("auth = %s/%s, want password/credential", res.Auth, res.AuthSource)
	}
	if !strings.Contains(res.ServerVersion, "Go") {
		t.Logf("server version: %s", res.ServerVersion)
	}
	if !app.Hub.Status(host.ID).Connected {
		t.Fatal("status should be connected")
	}
	if summary, err := testHostSummary(app, host.ID); err != nil || summary.HasPassword {
		t.Fatalf("host should have no own password: %+v err=%v", summary, err)
	}
}

func TestHostPasswordOverridesDefault(t *testing.T) {
	srv := startTestSSH(t, "right")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username:        "fallback",
		Password:        "wrong",
		PasswordChanged: true,
	})
	host := saveHost(t, app, HostInput{
		Name: "db-1", Address: "127.0.0.1", Port: srv.port(), Username: "tester",
		Password: "right", PasswordChanged: true,
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("connect failed: %s", res.Error)
	}
	if res.Auth != "password" || res.AuthSource != "host" {
		t.Fatalf("auth = %s/%s, want password/host", res.Auth, res.AuthSource)
	}
}

func TestKeyLoginHostAndDefault(t *testing.T) {
	srv := startTestSSH(t, "")
	keyPath, pub := makeKeyFile(t, t.TempDir())
	srv.authorize(pub)
	app := newTestApp(t)

	host := saveHost(t, app, HostInput{
		Name: "key-host", Address: "127.0.0.1", Port: srv.port(), Username: "tester",
		AuthMode: AuthKey, KeyPath: keyPath,
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("host key connect failed: %s", res.Error)
	}
	if res.Auth != "key" || res.AuthSource != "host" {
		t.Fatalf("auth = %s/%s, want key/host", res.Auth, res.AuthSource)
	}

	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", KeyPath: keyPath})
	other := saveHost(t, app, HostInput{Name: "default-key", Address: "127.0.0.1", Port: srv.port()})
	res = app.Hub.Connect(context.Background(), other.ID)
	if !res.Ok {
		t.Fatalf("default key connect failed: %s", res.Error)
	}
	if res.Auth != "key" || res.AuthSource != "credential" {
		t.Fatalf("auth = %s/%s, want key/credential", res.Auth, res.AuthSource)
	}
}

func TestAutoFallsBackToPassword(t *testing.T) {
	srv := startTestSSH(t, "pass123")
	keyPath, _ := makeKeyFile(t, t.TempDir()) // not authorized
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username: "tester", Password: "pass123", PasswordChanged: true,
	})
	host := saveHost(t, app, HostInput{
		Name: "mixed", Address: "127.0.0.1", Port: srv.port(), KeyPath: keyPath,
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("connect failed: %s", res.Error)
	}
	if res.Auth != "password" || res.AuthSource != "credential" {
		t.Fatalf("auth = %s/%s, want password/credential", res.Auth, res.AuthSource)
	}
}

func TestHostKeyMismatchAndTrust(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "hk", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("first connect failed: %s", res.Error)
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprint(srv.port()))
	if err := app.Store.RememberKnownHost(addr, "SHA256:changed"); err != nil {
		t.Fatal(err)
	}
	app.Hub.Disconnect(host.ID)
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok || !res.HostKeyChanged {
		t.Fatalf("expected host key mismatch, got %+v", res)
	}
	if err := app.Hub.TrustHost(host.ID); err != nil {
		t.Fatal(err)
	}
	res = app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("connect after trust failed: %s", res.Error)
	}
}

func TestHostKeyWithoutPromptDoesNotAutoTrust(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "hk-strict", Address: "127.0.0.1", Port: srv.port()})
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok {
		t.Fatal("headless first connection was auto-trusted")
	}
	addr := hostAddress(HostConfig{Address: "127.0.0.1", Port: srv.port(), Protocol: ProtocolSSH})
	if app.Store.KnownHost(addr) != "" {
		t.Fatal("headless first connection saved a fingerprint")
	}
}

func TestAutoTrustHostKeyOnFirstConnect(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{
		Name: "auto-trust", Address: "127.0.0.1", Port: srv.port(),
		AutoTrustHostKey: true, AutoTrustHostKeyChanged: true,
	})
	app.Hub.SetHostKeyPrompt(nil)
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("auto-trust connect failed: %s", res.Error)
	}
	addr := hostAddress(HostConfig{Address: "127.0.0.1", Port: srv.port(), Protocol: ProtocolSSH})
	if app.Store.KnownHost(addr) == "" {
		t.Fatal("auto-trust did not save the fingerprint")
	}
}

func TestAutoTrustStillRejectsChangedHostKey(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{
		Name: "auto-trust-change", Address: "127.0.0.1", Port: srv.port(),
		AutoTrustHostKey: true, AutoTrustHostKeyChanged: true,
	})
	app.Hub.SetHostKeyPrompt(nil)
	addr := hostAddress(HostConfig{Address: "127.0.0.1", Port: srv.port(), Protocol: ProtocolSSH})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("first auto-trust connect failed: %s", res.Error)
	}
	if err := app.Store.RememberKnownHost(addr, "SHA256:changed"); err != nil {
		t.Fatal(err)
	}
	app.Hub.Disconnect(host.ID)
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok || !res.HostKeyChanged {
		t.Fatalf("expected changed key to be rejected, got %+v", res)
	}
}

func TestHostKeyFirstConnectPrompt(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "hk-prompt", Address: "127.0.0.1", Port: srv.port()})
	addr := hostAddress(HostConfig{Address: "127.0.0.1", Port: srv.port(), Protocol: ProtocolSSH})

	var gotAddress, gotFingerprint, gotType string
	app.Hub.SetHostKeyPrompt(func(_ context.Context, address, fingerprint, keyType string) (HostKeyDecision, error) {
		gotAddress, gotFingerprint, gotType = address, fingerprint, keyType
		return HostKeyDecisionCancel, nil
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok || res.Error == "" {
		t.Fatalf("cancel should fail the login: %+v", res)
	}
	if gotAddress != addr || gotFingerprint == "" || gotType == "" {
		t.Fatalf("prompt = %q %q %q", gotAddress, gotFingerprint, gotType)
	}
	if app.Store.KnownHost(addr) != "" {
		t.Fatal("cancel saved the fingerprint")
	}

	app.Hub.SetHostKeyPrompt(func(_ context.Context, _, _, _ string) (HostKeyDecision, error) {
		return HostKeyDecisionOnce, nil
	})
	res = app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("one-time login failed: %s", res.Error)
	}
	if app.Store.KnownHost(addr) != "" {
		t.Fatal("one-time login saved the fingerprint")
	}
	app.Hub.Disconnect(host.ID)

	app.Hub.SetHostKeyPrompt(func(_ context.Context, _, fingerprint, _ string) (HostKeyDecision, error) {
		gotFingerprint = fingerprint
		return HostKeyDecisionSave, nil
	})
	res = app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("save login failed: %s", res.Error)
	}
	if app.Store.KnownHost(addr) != gotFingerprint {
		t.Fatalf("saved fingerprint = %q, want %q", app.Store.KnownHost(addr), gotFingerprint)
	}
}

func TestBatchExec(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h1 := saveHost(t, app, HostInput{Name: "one", Address: "127.0.0.1", Port: srv.port()})
	h2 := saveHost(t, app, HostInput{Name: "two", Address: "127.0.0.1", Port: srv.port()})
	var mu sync.Mutex
	var events []ExecEvent
	err := NewBatch(app).ExecAllAs(context.Background(), []string{h1.ID, h2.ID}, "echo hello; exit 3", ExecAsUser, func(ev ExecEvent) error {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	output := map[string]string{}
	exits := map[string]int{}
	starts := map[string]int{}
	for _, ev := range events {
		switch ev.Kind {
		case "stdout":
			raw, _ := base64.StdEncoding.DecodeString(ev.Data)
			output[ev.HostID] += string(raw)
		case "exit":
			exits[ev.HostID] = ev.ExitCode
		case "start":
			starts[ev.HostID]++
		case "error":
			t.Fatalf("error event for %s: %s", ev.HostID, ev.Error)
		}
	}
	for _, h := range []HostSummary{h1, h2} {
		if starts[h.ID] != 1 {
			t.Errorf("%s: start events = %d, want 1", h.Name, starts[h.ID])
		}
		if !strings.Contains(output[h.ID], "hello") {
			t.Errorf("%s: output = %q", h.Name, output[h.ID])
		}
		if exits[h.ID] != 3 {
			t.Errorf("%s: exit = %d, want 3", h.Name, exits[h.ID])
		}
	}
}

func TestSFTPUploadListDownload(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "files", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("connect: %s", res.Error)
	}
	local := t.TempDir()
	if err := os.MkdirAll(filepath.Join(local, "folder", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "a.txt"), []byte("alpha"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "folder", "nested", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := NewFilesAt(app, "")
	report, err := uploadTestPaths(files, context.Background(), host.ID, "upload", []string{
		filepath.Join(local, "a.txt"),
		filepath.Join(local, "folder"),
	})
	if err != nil {
		t.Fatalf("upload: %v (%+v)", err, report)
	}
	data, err := os.ReadFile(filepath.Join(srv.root, "upload", "a.txt"))
	if err != nil || string(data) != "alpha" {
		t.Fatalf("remote a.txt = %q, %v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(srv.root, "upload", "folder", "nested", "b.txt"))
	if err != nil || string(data) != "beta" {
		t.Fatalf("remote b.txt = %q, %v", data, err)
	}

	dir, err := files.ListAt(context.Background(), host.ID, "upload", "")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, entry := range dir.Entries {
		names[entry.Name] = true
	}
	if !names["a.txt"] || !names["folder"] {
		t.Fatalf("listing: %+v", dir.Entries)
	}
	if !strings.HasSuffix(dir.Path, "upload") {
		t.Fatalf("path = %s", dir.Path)
	}

	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "copy.txt")
	client, err := app.Hub.SFTP(context.Background(), host.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := downloadTo(context.Background(), client, "upload/a.txt", outPath); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(outPath); string(data) != "alpha" {
		t.Fatalf("download = %q", data)
	}

	if err := files.Mkdir(context.Background(), host.ID, "upload/newdir"); err != nil {
		t.Fatal(err)
	}
	if err := files.Rename(context.Background(), host.ID, "upload/a.txt", "upload/renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := files.Remove(context.Background(), host.ID, "upload/folder", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(srv.root, "upload", "folder")); !os.IsNotExist(err) {
		t.Fatal("folder should be removed")
	}
}

func TestSFTPEditFallsBackToShell(t *testing.T) {
	srv := startTestSSH(t, "pw")
	srv.readOnlySFTP = true
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "readonly-sftp", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	editPath := filepath.Join(srv.root, "edit.txt")
	if err := os.WriteFile(editPath, []byte("before\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := files.ReadText(context.Background(), host.ID, "edit.txt")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "before\n" {
		t.Fatalf("document = %+v", doc)
	}
	if err := saveTestText(files, context.Background(), host.ID, "edit.txt", "after from shell\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(editPath)
	if err != nil || string(data) != "after from shell\n" {
		t.Fatalf("saved file = %q, %v", data, err)
	}
	if info, err := os.Stat(editPath); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("saved mode = %v, %v", info, err)
	}
}

func TestSFTPEditPreservesGB18030(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "gbk-host", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	original := []byte("中文配置\nkey=值\n")
	encoded, err := simplifiedchinese.GB18030.NewEncoder().Bytes(original)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(srv.root, "gbk.conf")
	if err := os.WriteFile(path, encoded, 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := files.ReadText(context.Background(), host.ID, "gbk.conf")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != string(original) || doc.Encoding != textenc.TextEncodingGB18030 {
		t.Fatalf("decoded document = %+v", doc)
	}
	if _, err := files.SaveTextRevisionEncoded(context.Background(), host.ID, "gbk.conf", "中文配置\nkey=新值\n", doc.Encoding, doc.Revision); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(saved)
	if err != nil || string(decoded) != "中文配置\nkey=新值\n" {
		t.Fatalf("saved GB18030 = %q, err=%v", decoded, err)
	}
}
func TestSFTPCreateFile(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "create-host", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	if err := files.CreateFile(context.Background(), host.ID, "created.txt"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(srv.root, "created.txt"))
	if err != nil || info.Size() != 0 {
		t.Fatalf("created file = %v, %v", info, err)
	}
	if err := files.CreateFile(context.Background(), host.ID, "created.txt"); err == nil {
		t.Fatal("CreateFile overwrote an existing file")
	}
}

func TestSFTPCreateFileFallsBackToShell(t *testing.T) {
	srv := startTestSSH(t, "pw")
	srv.readOnlySFTP = true
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "create-readonly", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	if err := files.CreateFile(context.Background(), host.ID, "shell-created.txt"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(srv.root, "shell-created.txt"))
	if err != nil || info.Size() != 0 {
		t.Fatalf("shell-created file = %v, %v", info, err)
	}
}

func TestSFTPEditAndFolderZip(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "edit-host", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	editPath := filepath.Join(srv.root, "edit.txt")
	if err := os.WriteFile(editPath, []byte("line one\nline two\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := files.ReadText(context.Background(), host.ID, "edit.txt")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "line one\nline two\n" || doc.Path != "edit.txt" {
		t.Fatalf("document = %+v", doc)
	}
	if err := saveTestText(files, context.Background(), host.ID, "edit.txt", "changed\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(editPath)
	if err != nil || string(data) != "changed\n" {
		t.Fatalf("saved file = %q, %v", data, err)
	}
	if info, err := os.Stat(editPath); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("saved mode = %v, %v", info, err)
	}
	if err := os.WriteFile(filepath.Join(srv.root, "binary.bin"), []byte{0, 1, 2}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.ReadText(context.Background(), host.ID, "binary.bin"); err == nil {
		t.Fatal("binary file was accepted for editing")
	}

	if err := os.MkdirAll(filepath.Join(srv.root, "pack", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.root, "pack", "nested", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	if err := downloadTestFolder(files, context.Background(), host.ID, "pack", zipPath); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["pack/"] || !names["pack/nested/b.txt"] {
		t.Fatalf("zip entries = %v", names)
	}
}

func TestBatchUpload(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h1 := saveHost(t, app, HostInput{Name: "u1", Address: "127.0.0.1", Port: srv.port()})
	h2 := saveHost(t, app, HostInput{Name: "u2", Address: "127.0.0.1", Port: srv.port()})
	local := t.TempDir()
	if err := os.WriteFile(filepath.Join(local, "batch.txt"), []byte("batch-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	dones := map[string]bool{}
	err := NewBatch(app).UploadAllWithOverwrite(context.Background(), []string{h1.ID, h2.ID}, "batchdir", []string{filepath.Join(local, "batch.txt")}, true, func(ev UploadEvent) error {
		mu.Lock()
		defer mu.Unlock()
		if ev.Kind == "done" {
			dones[ev.HostID] = true
		}
		if ev.Kind == "error" {
			t.Errorf("upload error for %s: %s", ev.HostID, ev.Error)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !dones[h1.ID] || !dones[h2.ID] {
		t.Fatalf("done events: %+v", dones)
	}
	for _, h := range []HostSummary{h1, h2} {
		data, err := os.ReadFile(filepath.Join(srv.root, "batchdir", "batch.txt"))
		if err != nil || string(data) != "batch-data" {
			t.Fatalf("%s: remote = %q err=%v", h.Name, data, err)
		}
	}
}

func TestInteractiveShell(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "shell", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatal(res.Error)
	}
	info, err := app.Hub.OpenShell(context.Background(), host.ID, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := app.Hub.Shell(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if err := sh.Write([]byte("echo shell-$((1+1))\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		backlog := sh.Backlog()
		raw, _ := base64.StdEncoding.DecodeString(backlog)
		if strings.Contains(string(raw), "shell-2") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("shell output not received, backlog=%q", backlog)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestVaultPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	srv := startTestSSH(t, "persist")
	app, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	app.Hub.SetHostKeyPrompt(autoHostKeyPrompt)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "persist", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "p", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("connect: %s", res.Error)
	}
	app.Close()
	app2, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app2.Close()
	defaultID := app2.Store.Settings().DefaultCredentialID
	if defaultID == "" || app2.Store.Vault().Get(credentialPasswordKey(defaultID)) != "persist" {
		t.Fatal("credential password did not persist")
	}
	hosts := NewHosts(app2).List()
	if len(hosts) != 1 || hosts[0].ID != host.ID {
		t.Fatalf("hosts = %+v", hosts)
	}
	if res := app2.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("connect after restart: %s", res.Error)
	}
}

func requestString(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	n := int(binary.BigEndian.Uint32(payload[:4]))
	if n < 0 || n > len(payload)-4 {
		n = len(payload) - 4
	}
	return string(payload[4 : 4+n])
}

func TestBatchPasswordOverrideIsOneOff(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	host := saveHost(t, app, HostInput{
		Name: "batch", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthKey,
	})
	var got []ConnectResult
	err := NewBatch(app).ConnectAll(context.Background(), []string{host.ID}, &auth.Override{
		Mode: AuthPassword, Password: "pw",
	}, func(r ConnectResult) error {
		got = append(got, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Ok {
		t.Fatalf("batch override login failed: %+v", got)
	}
	if got[0].Auth != "password" || got[0].AuthSource != "batch" {
		t.Fatalf("auth = %s/%s, want password/batch", got[0].Auth, got[0].AuthSource)
	}
	summary, err := testHostSummary(app, host.ID)
	if err != nil || summary.HasPassword {
		t.Fatalf("override must not persist: %+v err=%v", summary, err)
	}
}

func TestKeyRejectedErrorNamesMissingPassword(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	keyPath, _ := makeKeyFile(t, t.TempDir())
	host := saveHost(t, app, HostInput{
		Name: "key-only", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthKey, KeyPath: keyPath,
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok {
		t.Fatal("login should fail")
	}
	if !strings.Contains(res.Error, "没有配置可回退的密码") {
		t.Fatalf("error should name the missing password: %q", res.Error)
	}
}

func TestShellResizeUpdatesPTY(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "resize", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatal(res.Error)
	}
	info, err := app.Hub.OpenShell(context.Background(), host.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := app.Hub.Shell(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if err := sh.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		srv.mu.Lock()
		cols, rows := srv.winCols, srv.winRows
		srv.mu.Unlock()
		if cols == 120 && rows == 40 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("window-change not received: cols=%d rows=%d", cols, rows)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestProxyJumpConnect(t *testing.T) {
	jump := startTestSSH(t, "pw")
	target := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username: "tester", Password: "pw", PasswordChanged: true,
	})
	saveHost(t, app, HostInput{Name: "jump", Address: "127.0.0.1", Port: jump.port()})
	targetHost := saveHost(t, app, HostInput{
		Name: "target", Address: "127.0.0.1", Port: target.port(), ProxyJump: "jump",
	})
	res := app.Hub.Connect(context.Background(), targetHost.ID)
	t.Logf("proxy connect ok=%v err=%s", res.Ok, res.Error)
	if !res.Ok {
		t.Fatalf("proxy connect failed: %s", res.Error)
	}
	if st := app.Hub.Status(targetHost.ID); !st.Connected {
		t.Fatalf("target not connected")
	}
	info, err := app.Hub.OpenShell(context.Background(), targetHost.ID, 100, 30)
	if err != nil {
		t.Fatalf("proxy shell: %v", err)
	}
	sh, err := app.Hub.Shell(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if err := sh.Write([]byte("echo proxy-$((3+4))\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		backlog := sh.Backlog()
		raw, _ := base64.StdEncoding.DecodeString(backlog)
		if strings.Contains(string(raw), "proxy-7") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("proxy shell output not received: %q", backlog)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestProxyCommandConnect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the helper uses POSIX environment assignment")
	}
	target := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username: "tester", Password: "pw", PasswordChanged: true,
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := "FLETRA_UI_PROXY_HELPER=" + shellQuote(target.listener.Addr().String()) + " " + shellQuote(exe) + " -test.run=^$"
	host := saveHost(t, app, HostInput{
		Name: "proxy-command", Address: "127.0.0.1", Port: target.port(),
		ProxyCommand: command, ProxyCommandEnabled: true,
	})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("proxy command connect failed: %s", res.Error)
	}
	if st := app.Hub.Status(host.ID); !st.Connected {
		t.Fatal("proxy command target not connected")
	}
	info, err := app.Hub.OpenShell(context.Background(), host.ID, 100, 30)
	if err != nil {
		t.Fatalf("proxy command shell: %v", err)
	}
	sh, err := app.Hub.Shell(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if err := sh.Write([]byte("echo command-$((2+5))\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		backlog := sh.Backlog()
		raw, _ := base64.StdEncoding.DecodeString(backlog)
		if strings.Contains(string(raw), "command-7") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("proxy command shell output not received: %q", backlog)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestProxyJumpHostProxyCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the helper uses POSIX environment assignment")
	}
	jump := startTestSSH(t, "pw")
	target := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username: "tester", Password: "pw", PasswordChanged: true,
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := "FLETRA_UI_PROXY_HELPER=" + shellQuote(jump.listener.Addr().String()) + " " + shellQuote(exe) + " -test.run=^$"
	saveHost(t, app, HostInput{
		Name: "jump-cmd", Address: "127.0.0.1", Port: jump.port(),
		ProxyCommand: command, ProxyCommandEnabled: true,
	})
	host := saveHost(t, app, HostInput{
		Name: "behind-jump-cmd", Address: "127.0.0.1", Port: target.port(),
		ProxyJump: "jump-cmd",
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("target through proxy-command jump failed: %s", res.Error)
	}
}

func TestOnDemandPasswordRecovery(t *testing.T) {
	srv := startTestSSH(t, "right")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester"})
	keyPath, _ := makeKeyFile(t, t.TempDir())
	host := saveHost(t, app, HostInput{
		Name: "needs-password", Address: "127.0.0.1", Port: srv.port(),
		AuthMode: AuthAuto, KeyPath: keyPath,
	})
	if res := app.Hub.Connect(context.Background(), host.ID); res.Ok {
		t.Fatal("unauthorized key should fail")
	} else if !isAuthError(res.Error) {
		t.Fatalf("error is not recognized as auth failure: %s", res.Error)
	}
	res := app.Hub.ConnectWith(context.Background(), host.ID, &auth.Override{Mode: AuthAuto, Password: "right"})
	if !res.Ok {
		t.Fatalf("interactive password failed: %s", res.Error)
	}
	if res.Auth != "password" {
		t.Fatalf("auth = %s, want password", res.Auth)
	}
	if err := NewHosts(app).SetPassword(host.ID, "right"); err != nil {
		t.Fatal(err)
	}
	app.Hub.Disconnect(host.ID)
	res = app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("saved password connect failed: %s", res.Error)
	}
	if res.Auth != "password" || res.AuthSource != "host" {
		t.Fatalf("auth = %s/%s, want password/host", res.Auth, res.AuthSource)
	}
}

func TestProxyJumpChain(t *testing.T) {
	jump1 := startTestSSH(t, "pw")
	jump2 := startTestSSH(t, "pw")
	target := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	saveHost(t, app, HostInput{Name: "jump1", Address: "127.0.0.1", Port: jump1.port()})
	saveHost(t, app, HostInput{Name: "jump2", Address: "127.0.0.1", Port: jump2.port()})
	host := saveHost(t, app, HostInput{
		Name: "behind-two", Address: "127.0.0.1", Port: target.port(), ProxyJump: "jump1, jump2",
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("two-hop proxy connect failed: %s", res.Error)
	}
}

func TestNoImplicitIdentityDiscovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	_, pub := makeKeyFile(t, sshDir)
	srv := startTestSSH(t, "")
	srv.authorize(pub)
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester"})
	host := saveHost(t, app, HostInput{Name: "no-implicit-key", Address: "127.0.0.1", Port: srv.port()})
	res := app.Hub.Connect(context.Background(), host.ID)
	if res.Ok {
		t.Fatalf("unconfigured host unexpectedly authenticated with ~/.ssh/id_ed25519")
	}
}

func TestSaveTextRevisionDetectsRemoteChange(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "revision-host", Address: "127.0.0.1", Port: srv.port()})
	files := NewFilesAt(app, "")

	editPath := filepath.Join(srv.root, "revision.txt")
	if err := os.WriteFile(editPath, []byte("original\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := files.ReadText(context.Background(), host.ID, "revision.txt")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Revision == "" {
		t.Fatal("read did not return a revision")
	}
	if err := os.WriteFile(editPath, []byte("outside edit\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := saveTestTextRevision(files, context.Background(), host.ID, "revision.txt", "editor edit\n", doc.Revision); !errors.Is(err, errRemoteChanged) {
		t.Fatalf("save error = %v, want remote-changed", err)
	}
	data, err := os.ReadFile(editPath)
	if err != nil || string(data) != "outside edit\n" {
		t.Fatalf("conflicting save overwrote file: %q, %v", data, err)
	}

	current, err := files.ReadText(context.Background(), host.ID, "revision.txt")
	if err != nil {
		t.Fatal(err)
	}
	revision, err := saveTestTextRevision(files, context.Background(), host.ID, "revision.txt", "editor edit\n", current.Revision)
	if err != nil || revision == "" {
		t.Fatalf("save with current revision = %q, %v", revision, err)
	}
	if data, _ := os.ReadFile(editPath); string(data) != "editor edit\n" {
		t.Fatalf("saved file = %q", data)
	}
}

// TestHostKeyPromptOutlivesDialTimeout: the confirmation dialog is part of
// the handshake, but the user's reading time must not consume the connect
// timeout. Before the fix the prompt got the dial context, so waiting longer
// than ConnectTimeoutSec cancelled a host that was reachable all along.
func TestHostKeyPromptOutlivesDialTimeout(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "hk-slow", Address: "127.0.0.1", Port: srv.port()})
	st := app.Store.Settings()
	st.ConnectTimeoutSec = 1
	if err := app.Store.SetSettings(st); err != nil {
		t.Fatal(err)
	}
	app.Hub.SetHostKeyPrompt(func(ctx context.Context, _, _, _ string) (HostKeyDecision, error) {
		select {
		case <-time.After(1500 * time.Millisecond):
			return HostKeyDecisionSave, nil
		case <-ctx.Done():
			return HostKeyDecisionCancel, ctx.Err()
		}
	})
	res := app.Hub.Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("a slow host-key confirmation consumed the connect timeout: %s", res.Error)
	}
}

func testHostSummary(app *App, id string) (HostSummary, error) {
	hc, err := app.Store.Host(id)
	if err != nil {
		return HostSummary{}, err
	}
	return app.Summary(hc), nil
}

func saveTestText(files *Files, ctx context.Context, hostID, remotePath, text string) error {
	_, err := files.SaveTextRevisionEncoded(ctx, hostID, remotePath, text, "utf-8", "")
	return err
}

func saveTestTextRevision(files *Files, ctx context.Context, hostID, remotePath, text, expected string) (string, error) {
	return files.SaveTextRevisionEncoded(ctx, hostID, remotePath, text, "utf-8", expected)
}

func uploadTestPaths(files *Files, ctx context.Context, hostID, remoteDir string, localPaths []string) (UploadReport, error) {
	return files.UploadPathsManaged(ctx, hostID, remoteDir, localPaths, 1, newTransferState(), transferCallbacks{})
}

func downloadTestFile(files *Files, ctx context.Context, hostID, remotePath, localPath string) error {
	return files.DownloadFileManaged(ctx, hostID, remotePath, localPath, 1, newTransferState(), transferCallbacks{})
}

func downloadTestFolder(files *Files, ctx context.Context, hostID, remotePath, localZip string) error {
	return files.DownloadFolderManaged(ctx, hostID, remotePath, localZip, transferCallbacks{})
}
