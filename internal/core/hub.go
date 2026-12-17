package core

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/pkg/sftp"
	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/hostproto"
	"golang.org/x/crypto/ssh"
)

// HostStatus tells the page when a connection starts, succeeds or ends.
var HostStatus = mygo.NewEvent[HostStatusEvent]("host:status")

// ShellData streams terminal output to the page.
var ShellData = mygo.NewEvent[ShellChunk]("shell:data")

// ShellClosedEvent tells the page a terminal ended.
var ShellClosedEvent = mygo.NewEvent[ShellClosed]("shell:closed")

// errKeepAliveTimeout reports a keepalive that never came back. It is a
// transport failure like any other, only produced by the local timer.
var errKeepAliveTimeout = errors.New(L("保活探测超时"))

// HostKeyDecision is a user's answer to the first-connection prompt.
type HostKeyDecision int

const (
	HostKeyDecisionCancel HostKeyDecision = iota
	HostKeyDecisionOnce
	HostKeyDecisionSave
)

// HostKeyPrompter asks the UI to confirm a host key before it is accepted.
// Returning Save persists the fingerprint; Once accepts it for this
// connection only; Cancel aborts the login.
type HostKeyPrompter func(ctx context.Context, address, fingerprint, keyType string) (HostKeyDecision, error)

// HostKeyMismatchError reports a server whose key differs from the pinned
// one.
type HostKeyMismatchError struct {
	Address  string
	Expected string
	Actual   string
	KeyType  string
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf(L("主机密钥与已记录的不一致（%s）：已记录 %s，服务器提供 %s（%s）。确认这是预期变更后，可点击「信任新指纹」。"),
		e.Address, e.Expected, e.Actual, e.KeyType)
}

// Hub owns SSH connections and terminal sessions.
type Hub struct {
	store     *Store
	mu        sync.Mutex
	conns     map[string]*Connection
	shells    map[string]*Shell
	terminals map[string]TerminalSession
	controls  map[string]*controlConn
	shellSeq  atomic.Uint64

	hostKeyMu     sync.RWMutex
	hostKeyPrompt HostKeyPrompter
}

// Connection is one SSH client to one host.
type Connection struct {
	hostID        string
	key           string
	mu            sync.Mutex
	client        *ssh.Client
	sftp          *sftp.Client
	serverVersion string
	auth          string
	authSource    string
	latency       time.Duration
	connectedAt   time.Time
	lastAlive     time.Time
	kaStop        chan struct{}
	proxies       []*ssh.Client

	// The dial handshake runs while mu is held, so it has its own state for
	// cancellation. abort closes the raw socket instead of waiting for a slow
	// SSH banner, which keeps closing a tab instant.
	aborting   atomic.Bool
	dialMu     sync.Mutex
	dialCancel context.CancelFunc
	dialRaw    net.Conn
}

type hostKeyAutoTrustKey struct{}

// WithAutoTrustHostKey marks a context whose SSH handshakes accept and save
// the server's host key without asking, including replacing a previously
// pinned key. Orchestration tasks use it so a batch run does not stop on a
// confirmation modal or a stale fingerprint after a host is rebuilt.
func WithAutoTrustHostKey(ctx context.Context) context.Context {
	return context.WithValue(ctx, hostKeyAutoTrustKey{}, true)
}

func autoTrustHostKey(ctx context.Context) bool {
	on, _ := ctx.Value(hostKeyAutoTrustKey{}).(bool)
	return on
}

func NewHub(store *Store) *Hub {
	return &Hub{
		store:     store,
		conns:     map[string]*Connection{},
		shells:    map[string]*Shell{},
		terminals: map[string]TerminalSession{},
		controls:  map[string]*controlConn{},
	}
}

// SetHostKeyPrompt installs the UI confirmation for unknown host keys.
// Without it (headless use and tests) the first key is trusted and saved.
func (h *Hub) SetHostKeyPrompt(fn HostKeyPrompter) {
	h.hostKeyMu.Lock()
	h.hostKeyPrompt = fn
	h.hostKeyMu.Unlock()
}

func (h *Hub) getHostKeyPrompt() HostKeyPrompter {
	h.hostKeyMu.RLock()
	defer h.hostKeyMu.RUnlock()
	return h.hostKeyPrompt
}

func hostAddress(hc HostConfig) string {
	port := hc.Port
	if port == 0 {
		port = hostproto.DefaultPort(hc.Protocol)
	}
	addr := strings.TrimSpace(hc.Address)
	// Pasting the common bracketed IPv6 form must not become `[[::1]]`.
	if strings.HasPrefix(addr, "[") && strings.HasSuffix(addr, "]") {
		addr = addr[1 : len(addr)-1]
	}
	return net.JoinHostPort(addr, strconv.Itoa(port))
}

func (h *Hub) hostAddr(hc HostConfig) string { return hostAddress(hc) }

// Connect connects to a host, if it is not already connected, and reports
// the outcome. No Go error is returned: failures come in Result.Error so the
// page can show the host key fingerprint and offer to trust it.
func (h *Hub) Connect(ctx context.Context, hostID string) ConnectResult {
	return h.ConnectWith(ctx, hostID, nil)
}

// ConnectWith logs in with a one-off authentication override, used by the
// batch login form. An already connected host keeps its connection.
func (h *Hub) ConnectWith(ctx context.Context, hostID string, override *auth.Override) ConnectResult {
	res := ConnectResult{HostID: hostID}
	start := time.Now()
	conn, err := h.ensure(ctx, hostID, override)
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		var mismatch *HostKeyMismatchError
		if errors.As(err, &mismatch) {
			res.HostKeyChanged = true
			res.HostKey = mismatch.Actual
		}
		HostStatus.Broadcast(HostStatusEvent{HostID: hostID, Status: "error", Error: res.Error})
		return res
	}
	conn.mu.Lock()
	res.Ok = true
	res.Auth = conn.auth
	res.AuthSource = conn.authSource
	res.ServerVersion = conn.serverVersion
	res.LatencyMs = conn.latency.Milliseconds()
	conn.mu.Unlock()
	return res
}

// Ensure returns a live connection, dialing when needed.
func (h *Hub) Ensure(ctx context.Context, hostID string) (*Connection, error) {
	return h.ensure(ctx, hostID, nil)
}

func (h *Hub) ensure(ctx context.Context, hostID string, override *auth.Override) (*Connection, error) {
	return h.ensureKey(ctx, hostID, hostID, override)
}

// ensureKey keeps one independent SSH connection per connection key. hostID
// still identifies the saved host for authentication, status and terminals.
func (h *Hub) ensureKey(ctx context.Context, hostID, key string, override *auth.Override) (*Connection, error) {
	if key == "" {
		key = hostID
	}
	host, err := h.store.Host(hostID)
	if err != nil {
		return nil, err
	}
	if !hostproto.IsSSH(host.Protocol) {
		return nil, errors.New(L("该主机不是 SSH 协议"))
	}
	h.mu.Lock()
	conn := h.conns[key]
	if conn == nil {
		conn = &Connection{hostID: hostID, key: key}
		h.conns[key] = conn
	}
	h.mu.Unlock()
	conn.mu.Lock()
	client := conn.client
	lastAlive := conn.lastAlive
	conn.mu.Unlock()
	// A hot connection does not need a round-trip probe before every SFTP
	// request. The 30s keepalive still drops dead links; probe at most once
	// every 10s so a burst of directory listings costs no extra RTT.
	if client != nil && time.Since(lastAlive) >= 10*time.Second && !h.clientAlive(conn) {
		conn.close()
	}
	if err := h.dial(ctx, conn, host, override); err != nil {
		return conn, err
	}
	return conn, nil
}

// ClientAs opens a one-off SSH client with an explicit credential override.
// It is used for root execution: the root login must not replace the host's
// normal cached connection. The returned cleanup closes the client and any
// proxy jumpers.
func (h *Hub) ClientAs(ctx context.Context, hostID string, override *auth.Override) (*ssh.Client, func(), error) {
	host, err := h.store.Host(hostID)
	if err != nil {
		return nil, nil, err
	}
	if !hostproto.IsSSH(host.Protocol) {
		return nil, nil, errors.New(L("该主机不是 SSH 协议"))
	}
	plan, err := auth.BuildPlanOverride(h.store, host, override)
	if err != nil {
		return nil, nil, err
	}
	addr := h.hostAddr(host)
	timeout := time.Duration(h.store.Settings().ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, proxies, err := h.dialTransport(dialCtx, host, timeout, plan.Username)
	if err != nil {
		return nil, nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            plan.Username,
		Auth:            plan.Methods,
		HostKeyCallback: h.hostKeyCallback(ctx, host),
		Timeout:         timeout,
		ClientVersion:   "SSH-2.0-Fletra_0.2",
	}
	cc, chans, reqs, err := sshHandshake(ctx, raw, addr, cfg, timeout)
	if err != nil {
		_ = raw.Close()
		for _, proxy := range proxies {
			_ = proxy.Close()
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, nil, fmt.Errorf(L("登录 %s 失败：%s（%w）"), addr, authFailureHint(plan), err)
		}
		return nil, nil, fmt.Errorf(L("登录 %s 失败：%w"), addr, err)
	}
	client := ssh.NewClient(cc, chans, reqs)
	cleanup := func() {
		_ = client.Close()
		for i := len(proxies) - 1; i >= 0; i-- {
			_ = proxies[i].Close()
		}
	}
	return client, cleanup, nil
}

func (h *Hub) dial(ctx context.Context, conn *Connection, host HostConfig, override *auth.Override) error {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if conn.aborting.Load() {
		return errors.New(L("连接已取消"))
	}
	if conn.client != nil {
		return nil
	}
	plan, err := auth.BuildPlanOverride(h.store, host, override)
	if err != nil {
		h.forget(conn)
		return err
	}
	addr := h.hostAddr(host)
	timeout := time.Duration(h.store.Settings().ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	HostStatus.Broadcast(HostStatusEvent{HostID: host.ID, Status: "connecting"})
	start := time.Now()
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn.dialMu.Lock()
	if conn.aborting.Load() {
		conn.dialMu.Unlock()
		return errors.New(L("连接已取消"))
	}
	conn.dialCancel = cancel
	conn.dialMu.Unlock()
	defer func() {
		conn.dialMu.Lock()
		conn.dialCancel = nil
		conn.dialRaw = nil
		conn.dialMu.Unlock()
	}()
	raw, proxies, err := h.dialTransport(dialCtx, host, timeout, plan.Username)
	if err != nil {
		h.forget(conn)
		return err
	}
	conn.dialMu.Lock()
	if conn.aborting.Load() {
		conn.dialMu.Unlock()
		_ = raw.Close()
		for _, proxy := range proxies {
			_ = proxy.Close()
		}
		h.forget(conn)
		return errors.New(L("连接已取消"))
	}
	conn.dialRaw = raw
	conn.dialMu.Unlock()
	cfg := &ssh.ClientConfig{
		User:            plan.Username,
		Auth:            plan.Methods,
		HostKeyCallback: h.hostKeyCallback(ctx, host),
		Timeout:         timeout,
		ClientVersion:   "SSH-2.0-Fletra_0.2",
	}
	cc, chans, reqs, err := sshHandshake(ctx, raw, addr, cfg, timeout)
	if err != nil {
		_ = raw.Close()
		for _, proxy := range proxies {
			_ = proxy.Close()
		}
		h.forget(conn)
		if conn.aborting.Load() {
			return errors.New(L("连接已取消"))
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return fmt.Errorf(L("登录 %s 失败：%s（%w）"), addr, authFailureHint(plan), err)
		}
		if plan.Warning != "" {
			return fmt.Errorf("%s：%w", plan.Warning, err)
		}
		return fmt.Errorf(L("登录 %s 失败：%w"), addr, err)
	}
	conn.dialMu.Lock()
	conn.dialRaw = nil
	conn.dialMu.Unlock()
	client := ssh.NewClient(cc, chans, reqs)
	conn.client = client
	conn.lastAlive = time.Now()
	conn.proxies = proxies
	conn.serverVersion = string(cc.ServerVersion())
	conn.auth = "password"
	conn.authSource = plan.PasswordSource
	if plan.KeyUsed.Load() {
		conn.auth = "key"
		conn.authSource = plan.KeySource
	}
	conn.latency = time.Since(start)
	conn.connectedAt = time.Now()
	if conn.aborting.Load() || !h.isCurrent(conn) {
		conn.client = nil
		conn.proxies = nil
		closeSSHClient(client, proxies)
		h.forget(conn)
		return errors.New(L("连接已取消"))
	}
	// A re-dial reuses the same Connection object after a half-open link is
	// dropped. The old keepalive channel is already closed, so every dial gets
	// a fresh generation; otherwise the new keepalive exits immediately and a
	// later network drop goes unnoticed until TCP times out.
	if conn.kaStop != nil {
		close(conn.kaStop)
	}
	conn.kaStop = make(chan struct{})
	go h.keepAlive(conn, host, conn.kaStop)
	HostStatus.Broadcast(HostStatusEvent{
		HostID:        host.ID,
		Status:        "connected",
		Auth:          conn.auth,
		AuthSource:    conn.authSource,
		LatencyMs:     conn.latency.Milliseconds(),
		ServerVersion: conn.serverVersion,
	})
	return nil
}

// authFailureHint turns ssh's "no supported methods remain" into a message
// that names the missing credential instead of only the attempted methods.
func authFailureHint(plan *auth.Plan) string {
	switch {
	case plan.Key && plan.Password:
		return L("服务器拒绝了私钥和密码。请检查用户名、私钥/口令、密码，以及服务器允许的认证方式")
	case plan.Key:
		return L("服务器拒绝了私钥，且没有配置可回退的密码。请为这台主机填写密码，或在「默认凭据」中设置默认密码")
	case plan.Password:
		return L("服务器拒绝了密码。请检查密码，或改用私钥登录")
	default:
		return L("没有可用的凭据。请填写密码或指定私钥，或在「默认凭据」中设置")
	}
}

func (h *Hub) hostKeyCallback(ctx context.Context, host HostConfig) ssh.HostKeyCallback {
	addr := h.hostAddr(host)
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		known := h.store.KnownHost(addr)
		if autoTrustHostKey(ctx) {
			if known == fingerprint {
				return nil
			}
			return h.store.RememberKnownHost(addr, fingerprint)
		}
		if known == "" {
			if host.AutoTrustHostKey {
				return h.store.RememberKnownHost(addr, fingerprint)
			}
			prompt := h.getHostKeyPrompt()
			if prompt == nil {
				return fmt.Errorf(L("首次连接尚未确认主机指纹（%s，%s）；未自动信任。"), addr, fingerprint)
			}
			decision, err := prompt(ctx, addr, fingerprint, key.Type())
			if err != nil {
				return err
			}
			switch decision {
			case HostKeyDecisionSave:
				return h.store.RememberKnownHost(addr, fingerprint)
			case HostKeyDecisionOnce:
				return nil
			default:
				return errors.New(L("已取消主机指纹确认"))
			}
		}
		if known == fingerprint {
			return nil
		}
		return &HostKeyMismatchError{Address: addr, Expected: known, Actual: fingerprint, KeyType: key.Type()}
	}
}

// clientAlive verifies a cached connection before it is reused. A half-open
// TCP connection otherwise makes retries fail with EOF until the 30s keepalive
// notices the drop.
func (h *Hub) clientAlive(conn *Connection) bool {
	conn.mu.Lock()
	client := conn.client
	conn.mu.Unlock()
	if client == nil {
		return false
	}
	err := probeAlive(client, 2*time.Second)
	if err == nil {
		conn.mu.Lock()
		conn.lastAlive = time.Now()
		conn.mu.Unlock()
		return true
	}
	return false
}

// probeAlive sends an OpenSSH keepalive and gives up after timeout. A
// half-open TCP link never answers and never errors on its own, so a blocking
// SendRequest would park the keepalive loop forever instead of dropping the
// dead connection.
func probeAlive(client *ssh.Client, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return errKeepAliveTimeout
	}
}

func (h *Hub) keepAlive(conn *Connection, host HostConfig, stop <-chan struct{}) {
	if host.KeepAliveDisabled {
		return
	}
	interval := 30 * time.Second
	if host.KeepAliveInterval > 0 {
		interval = time.Duration(host.KeepAliveInterval) * time.Second
	}
	countMax := host.KeepAliveCountMax
	if countMax <= 0 {
		countMax = 3
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	failures := 0
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			conn.mu.Lock()
			client := conn.client
			conn.mu.Unlock()
			if client == nil {
				return
			}
			probeTimeout := interval
			if probeTimeout > 15*time.Second {
				probeTimeout = 15 * time.Second
			}
			if probeTimeout < 3*time.Second {
				probeTimeout = 3 * time.Second
			}
			if err := probeAlive(client, probeTimeout); err != nil {
				// The request can block while a reconnect replaces the client.
				// Never drop the new connection because the old channel failed.
				select {
				case <-stop:
					return
				default:
				}
				conn.mu.Lock()
				current := conn.client == client
				conn.mu.Unlock()
				if !current {
					return
				}
				failures++
				if failures < countMax {
					continue
				}
				h.drop(conn, L("连接已断开：")+err.Error())
				return
			}
			failures = 0
			conn.mu.Lock()
			if conn.client == client {
				conn.lastAlive = time.Now()
			}
			conn.mu.Unlock()
		}
	}
}

func closeSSHClient(client *ssh.Client, proxies []*ssh.Client) {
	if client != nil {
		_ = client.Close()
	}
	for i := len(proxies) - 1; i >= 0; i-- {
		_ = proxies[i].Close()
	}
}

func (h *Hub) isCurrent(conn *Connection) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[conn.key] == conn
}

func (h *Hub) forget(conn *Connection) bool {
	h.mu.Lock()
	current := h.conns[conn.key] == conn
	if current {
		delete(h.conns, conn.key)
	}
	h.mu.Unlock()
	return current
}

func (h *Hub) drop(conn *Connection, reason string) {
	conn.close()
	if h.forget(conn) {
		HostStatus.Broadcast(HostStatusEvent{HostID: conn.hostID, Status: "disconnected", Error: reason})
	}
}

// abort stops an in-flight SSH dial without waiting for the handshake mutex.
// It is safe to call on an established connection; close still releases the
// client and proxy sockets afterwards.
func (c *Connection) abort() {
	c.aborting.Store(true)
	c.dialMu.Lock()
	cancel := c.dialCancel
	raw := c.dialRaw
	c.dialCancel = nil
	c.dialRaw = nil
	c.dialMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if raw != nil {
		_ = raw.Close()
	}
}

func (c *Connection) close() {
	c.mu.Lock()
	client := c.client
	sftpClient := c.sftp
	c.client = nil
	c.sftp = nil
	c.lastAlive = time.Time{}
	proxies := c.proxies
	c.proxies = nil
	stop := c.kaStop
	c.kaStop = nil
	c.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if sftpClient != nil {
		sftpOwners.Delete(sftpClient)
		_ = sftpClient.Close()
	}
	if client != nil {
		_ = client.Close()
	}
	for i := len(proxies) - 1; i >= 0; i-- {
		_ = proxies[i].Close()
	}
}

// Disconnect closes a host's connection and every terminal on it.
func (h *Hub) Disconnect(hostID string) {
	h.closeControl(hostID)
	h.mu.Lock()
	var conns []*Connection
	for key, conn := range h.conns {
		if conn.hostID == hostID {
			conns = append(conns, conn)
			delete(h.conns, key)
		}
	}
	var terms []TerminalSession
	termIDs := map[string]bool{}
	for id, term := range h.terminals {
		if term.HostID() == hostID {
			terms = append(terms, term)
			termIDs[id] = true
		}
	}
	var shells []*Shell
	for id, sh := range h.shells {
		if sh.HostID == hostID && !termIDs[id] {
			shells = append(shells, sh)
		}
	}
	h.mu.Unlock()
	for _, term := range terms {
		term.Close()
	}
	for _, sh := range shells {
		sh.Close()
	}
	for _, conn := range conns {
		conn.abort()
		conn.close()
	}
	if len(conns) > 0 || len(terms) > 0 || len(shells) > 0 {
		HostStatus.Broadcast(HostStatusEvent{HostID: hostID, Status: "disconnected"})
	}
}

// ForceDisconnect returns immediately and tears the host down in the
// background. Closing a tab must never wait for a TCP dial or SSH banner that
// is stuck behind a slow network.
func (h *Hub) ForceDisconnect(hostID string) {
	h.closeControl(hostID)
	h.mu.Lock()
	var conns []*Connection
	for key, conn := range h.conns {
		if conn.hostID == hostID {
			conns = append(conns, conn)
			delete(h.conns, key)
		}
	}
	var terms []TerminalSession
	var shells []*Shell
	for id, term := range h.terminals {
		if term.HostID() == hostID {
			terms = append(terms, term)
			delete(h.terminals, id)
			delete(h.shells, id)
		}
	}
	for id, sh := range h.shells {
		if sh.HostID == hostID {
			shells = append(shells, sh)
			delete(h.shells, id)
		}
	}
	h.mu.Unlock()

	for _, conn := range conns {
		conn.abort()
	}
	for _, term := range terms {
		go term.Close()
	}
	for _, sh := range shells {
		go sh.Close()
	}
	for _, conn := range conns {
		go conn.close()
	}
	if len(conns) > 0 || len(terms) > 0 || len(shells) > 0 {
		HostStatus.Broadcast(HostStatusEvent{HostID: hostID, Status: "disconnected"})
	}
}

// DisconnectAll closes every connection and terminal.
func (h *Hub) DisconnectAll() {
	h.mu.Lock()
	ids := map[string]bool{}
	for _, conn := range h.conns {
		ids[conn.hostID] = true
	}
	for _, term := range h.terminals {
		ids[term.HostID()] = true
	}
	for _, sh := range h.shells {
		ids[sh.HostID] = true
	}
	// A local-SSH control channel can outlive its terminal and has no entry
	// in conns/terminals. Include it so closing the app (or rotating
	// credentials) does not leave an ssh helper process behind.
	for id := range h.controls {
		ids[id] = true
	}
	h.mu.Unlock()
	for id := range ids {
		h.Disconnect(id)
	}
}

// Status reports a host's current connection.
func (h *Hub) Status(hostID string) ConnectionStatus {
	h.mu.Lock()
	conn := h.conns[hostID]
	host, _ := h.store.Host(hostID)
	terminalAlive := false
	if conn == nil {
		for _, term := range h.terminals {
			if term.HostID() == hostID && !term.Closed() {
				terminalAlive = true
				break
			}
		}
	}
	h.mu.Unlock()
	if conn == nil {
		if terminalAlive {
			return ConnectionStatus{HostID: hostID, Connected: true, Auth: hostproto.Label(host.Protocol), ServerVersion: hostproto.Label(host.Protocol), Since: time.Now()}
		}
		return ConnectionStatus{HostID: hostID}
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if conn.client == nil {
		return ConnectionStatus{HostID: hostID}
	}
	return ConnectionStatus{
		HostID:        hostID,
		Connected:     true,
		Auth:          conn.auth,
		AuthSource:    conn.authSource,
		LatencyMs:     conn.latency.Milliseconds(),
		ServerVersion: conn.serverVersion,
		Since:         conn.connectedAt,
	}
}

// StatusKey reports one independent connection key without falling back to
// another session of the same host.
func (h *Hub) StatusKey(hostID, key string) ConnectionStatus {
	if key == "" {
		key = hostID
	}
	h.mu.Lock()
	conn := h.conns[key]
	h.mu.Unlock()
	if conn == nil {
		return ConnectionStatus{HostID: hostID}
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if conn.client == nil {
		return ConnectionStatus{HostID: hostID}
	}
	return ConnectionStatus{
		HostID:        hostID,
		Connected:     true,
		Auth:          conn.auth,
		AuthSource:    conn.authSource,
		LatencyMs:     conn.latency.Milliseconds(),
		ServerVersion: conn.serverVersion,
		Since:         conn.connectedAt,
	}
}

// ForceDisconnectKey closes exactly one session connection. Terminals and
// other sessions of the same host are left untouched.
func (h *Hub) ForceDisconnectKey(key string) {
	if key == "" {
		return
	}
	h.mu.Lock()
	conn := h.conns[key]
	delete(h.conns, key)
	h.mu.Unlock()
	if conn == nil {
		return
	}
	conn.abort()
	go conn.close()
}

// sftpOwners maps a cached SFTP channel back to its SSH connection. An
// operation can close only the SFTP channel on cancellation, leaving the
// interactive shell on the same SSH connection untouched. The next SFTP call
// opens a fresh channel through Hub.SFTPKey.
var sftpOwners sync.Map // map[*sftp.Client]*Connection

func closeSFTPClient(client *sftp.Client) {
	if client == nil {
		return
	}
	if owner, ok := sftpOwners.LoadAndDelete(client); ok {
		conn := owner.(*Connection)
		conn.mu.Lock()
		if conn.sftp == client {
			conn.sftp = nil
		}
		conn.mu.Unlock()
	}
	_ = client.Close()
}

// closeSFTPOnCancel closes the SFTP channel when the operation context is
// canceled. SFTP reads and writes have no context parameter; closing the
// channel is the only way to unblock a server that stops answering in the
// middle of a transfer. The SSH connection and its terminals stay alive.
func closeSFTPOnCancel(ctx context.Context, client *sftp.Client) func() bool {
	if ctx == nil || client == nil {
		return func() bool { return false }
	}
	return context.AfterFunc(ctx, func() { closeSFTPClient(client) })
}

// SFTP returns an SFTP client for a host, connecting and opening it when
// needed.
func (h *Hub) SFTP(ctx context.Context, hostID string) (*sftp.Client, error) {
	return h.SFTPKey(ctx, hostID, hostID)
}

// SFTPStandaloneKey opens a dedicated SFTP channel over an existing SSH
// connection. Transfers in the queue use one channel each: cancelling or
// pausing one transfer must not tear down the channel another transfer is
// using, and the next SFTP call can open a fresh channel without disturbing
// the cached one used by the file browser.
func (h *Hub) SFTPStandaloneKey(ctx context.Context, hostID, key string) (*sftp.Client, error) {
	if key == "" {
		key = hostID
	}
	if h.store.IsTempHost(hostID) {
		if socket := h.store.TempControl(hostID); socket != "" {
			return h.controlClient(ctx, hostID, socket)
		}
	}
	conn, err := h.ensureKey(ctx, hostID, key, nil)
	if err != nil {
		return nil, err
	}
	conn.mu.Lock()
	sshClient := conn.client
	conn.mu.Unlock()
	if sshClient == nil {
		return nil, errors.New(L("未连接"))
	}
	client, err := sftp.NewClient(sshClient)
	if err != nil {
		return nil, fmt.Errorf(L("打开 SFTP 失败：%w"), err)
	}
	return client, nil
}

// SFTPKey returns the SFTP client attached to one independent connection key.
func (h *Hub) SFTPKey(ctx context.Context, hostID, key string) (*sftp.Client, error) {
	if key == "" {
		key = hostID
	}
	if h.store.IsTempHost(hostID) {
		if socket := h.store.TempControl(hostID); socket != "" {
			return h.controlClient(ctx, hostID, socket)
		}
	}
	conn, err := h.ensureKey(ctx, hostID, key, nil)
	if err != nil {
		return nil, err
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if conn.client == nil {
		return nil, errors.New(L("未连接"))
	}
	if conn.sftp != nil {
		return conn.sftp, nil
	}
	client, err := sftp.NewClient(conn.client)
	if err != nil {
		return nil, fmt.Errorf(L("打开 SFTP 失败：%w"), err)
	}
	conn.sftp = client
	sftpOwners.Store(client, conn)
	// A server can close the SFTP subsystem while the SSH connection and its
	// shell remain healthy. Wait publishes that event; clear the cache so the
	// next file-browser call opens a fresh channel instead of returning the
	// dead one forever.
	go func() {
		_ = client.Wait()
		conn.mu.Lock()
		if conn.sftp == client {
			conn.sftp = nil
			sftpOwners.Delete(client)
		}
		conn.mu.Unlock()
		_ = client.Close()
	}()
	return client, nil
}

// TrustHost forgets a pinned host key and drops the connection, so the next
// login trusts the key the server presents.
func (h *Hub) TrustHost(hostID string) error {
	host, err := h.store.Host(hostID)
	if err != nil {
		return err
	}
	if !hostproto.IsSSH(host.Protocol) {
		return errors.New(L("该主机不是 SSH 协议"))
	}
	if err := h.store.ForgetKnownHost(h.hostAddr(host)); err != nil {
		return err
	}
	h.Disconnect(hostID)
	return nil
}

// Shell is an interactive terminal on a host.
type Shell struct {
	ID        string
	HostID    string
	hub       *Hub
	sess      *ssh.Session
	stdin     io.WriteCloser
	closed    atomic.Bool
	done      chan struct{}
	closeOnce sync.Once

	mu        sync.Mutex
	backlog   []byte
	output    func([]byte)
	onClosed  func(string)
	closeNote sync.Once
}

// OpenTerminal opens a terminal using the host's configured protocol. SSH
// keeps its existing shell service; Telnet and serial create raw terminal
// sessions that share the same UI surface.
func (h *Hub) OpenTerminal(ctx context.Context, hostID string, cols, rows int) (ShellInfo, error) {
	return h.OpenTerminalKey(ctx, hostID, hostID, cols, rows)
}

// OpenTerminalKey opens a terminal on a specific independent connection.
func (h *Hub) OpenTerminalKey(ctx context.Context, hostID, key string, cols, rows int) (ShellInfo, error) {
	host, err := h.store.Host(hostID)
	if err != nil {
		return ShellInfo{}, err
	}
	switch hostproto.NormalizeProtocol(host.Protocol) {
	case ProtocolTelnet:
		return h.openTelnetShell(ctx, host, cols, rows)
	case ProtocolSerial:
		return h.openSerialShell(host, cols, rows)
	default:
		info, err := h.OpenShellKey(ctx, hostID, key, cols, rows)
		if err != nil {
			return ShellInfo{}, err
		}
		sh, err := h.Shell(info.ShellID)
		if err != nil {
			return ShellInfo{}, err
		}
		h.addTerminal(&sshTerminal{sh: sh})
		return info, nil
	}
}

// OpenShell opens an SSH terminal and returns its ID.
func (h *Hub) OpenShell(ctx context.Context, hostID string, cols, rows int) (ShellInfo, error) {
	return h.OpenShellKey(ctx, hostID, hostID, cols, rows)
}

// OpenShellKey opens a shell on one specific independent SSH connection.
func (h *Hub) OpenShellKey(ctx context.Context, hostID, key string, cols, rows int) (ShellInfo, error) {
	host, err := h.store.Host(hostID)
	if err != nil {
		return ShellInfo{}, err
	}
	if !hostproto.IsSSH(host.Protocol) {
		return ShellInfo{}, errors.New(L("该主机不是 SSH 协议"))
	}
	conn, err := h.ensureKey(ctx, hostID, key, nil)
	if err != nil {
		return ShellInfo{}, err
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	conn.mu.Lock()
	client := conn.client
	conn.mu.Unlock()
	if client == nil {
		return ShellInfo{}, errors.New(L("未连接"))
	}
	sess, err := client.NewSession()
	if err != nil {
		// A server can refuse a new channel because of MaxSessions or a
		// per-user limit while the connection and the existing terminals are
		// perfectly healthy. Dropping the shared connection here would close
		// every other tab on this host; let the keepalive decide whether the
		// transport itself is dead.
		return ShellInfo{}, fmt.Errorf(L("创建终端失败：%w"), err)
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = sess.Close()
		return ShellInfo{}, fmt.Errorf(L("申请 PTY 失败：%w"), err)
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return ShellInfo{}, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return ShellInfo{}, err
	}
	if err := sess.Shell(); err != nil {
		_ = sess.Close()
		return ShellInfo{}, fmt.Errorf(L("打开 shell 失败：%w"), err)
	}
	id := "sh_" + strconv.FormatUint(h.shellSeq.Add(1), 10)
	sh := &Shell{ID: id, HostID: hostID, hub: h, sess: sess, stdin: stdin, done: make(chan struct{})}
	h.mu.Lock()
	h.shells[id] = sh
	h.mu.Unlock()
	go sh.pump(stdout)
	return ShellInfo{ShellID: id, HostID: hostID}, nil
}

func (s *Shell) pump(stdout io.Reader) {
	defer close(s.done)
	buf := make([]byte, 32*1024)
	for {
		n, err := stdout.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			s.appendBacklog(data)
			_ = ShellData.Broadcast(ShellChunk{ShellID: s.ID, Data: base64.StdEncoding.EncodeToString(data)})
		}
		if err != nil {
			break
		}
	}
	waitErr := s.sess.Wait()
	reason := L("终端已结束")
	if waitErr != nil {
		reason = waitErr.Error()
	}
	s.closed.Store(true)
	ShellClosedEvent.Broadcast(ShellClosed{ShellID: s.ID, Reason: reason})
	s.notifyClosed(reason)
	s.hub.removeShell(s.ID)
}

const shellBacklogLimit = 256 << 10

func (s *Shell) appendBacklog(data []byte) {
	s.mu.Lock()
	s.backlog = append(s.backlog, data...)
	if len(s.backlog) > shellBacklogLimit {
		excess := len(s.backlog) - shellBacklogLimit
		s.backlog = append([]byte(nil), s.backlog[excess:]...)
	}
	output := s.output
	s.mu.Unlock()
	if output != nil {
		safeTerminalCallback(func() { output(data) })
	}
}

// AttachOutput installs a callback that receives terminal output as it
// arrives and returns the backlog collected so far. Setting the callback and
// reading the backlog under one lock means no bytes are delivered twice or
// missed. The callback runs on the terminal's reader goroutine.
func (s *Shell) AttachOutput(fn func([]byte)) string {
	s.mu.Lock()
	s.output = fn
	backlog := base64.StdEncoding.EncodeToString(s.backlog)
	s.mu.Unlock()
	return backlog
}

// SetClosed installs a callback that runs once when the terminal ends.
func (s *Shell) SetClosed(fn func(string)) {
	s.mu.Lock()
	s.onClosed = fn
	s.mu.Unlock()
}

func (s *Shell) notifyClosed(reason string) {
	s.closeNote.Do(func() {
		s.mu.Lock()
		fn := s.onClosed
		s.mu.Unlock()
		if fn != nil {
			safeTerminalCallback(func() { fn(reason) })
		}
	})
}

// Backlog returns the terminal's recent output, so a reopened view can
// repaint.
func (s *Shell) Backlog() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return base64.StdEncoding.EncodeToString(s.backlog)
}

// Closed reports whether the terminal has ended.
func (s *Shell) Closed() bool { return s.closed.Load() }

// Write sends input to the terminal.
func (s *Shell) Write(data []byte) error {
	if s.closed.Load() {
		return errors.New(L("终端已关闭"))
	}
	_, err := s.stdin.Write(data)
	return err
}

// Resize tells the remote PTY the new size.
func (s *Shell) Resize(cols, rows int) error {
	if s.closed.Load() {
		return errors.New(L("终端已关闭"))
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	return s.sess.WindowChange(rows, cols)
}

// Close ends the terminal.
func (s *Shell) Close() {
	s.closeOnce.Do(func() {
		// Mark closed before closing the session so a reply pump or resize
		// worker cannot start a new write against a session that is already
		// being torn down.
		s.closed.Store(true)
		_ = s.sess.Close()
		s.notifyClosed(L("终端已关闭"))
		s.hub.removeShell(s.ID)
	})
}

func (h *Hub) Shell(id string) (*Shell, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sh := h.shells[id]
	if sh == nil {
		return nil, errors.New(L("终端不存在或已关闭"))
	}
	return sh, nil
}

func (h *Hub) removeShell(id string) {
	h.mu.Lock()
	delete(h.shells, id)
	delete(h.terminals, id)
	h.mu.Unlock()
}

// Terminal returns the protocol-neutral session used by the terminal UI.
func (h *Hub) Terminal(id string) (TerminalSession, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if term := h.terminals[id]; term != nil {
		return term, nil
	}
	if sh := h.shells[id]; sh != nil {
		return &sshTerminal{sh: sh}, nil
	}
	return nil, errors.New(L("终端不存在或已关闭"))
}

func (h *Hub) addTerminal(term TerminalSession) {
	h.mu.Lock()
	h.terminals[term.ID()] = term
	h.mu.Unlock()
}

func (h *Hub) removeTerminal(id string) {
	h.mu.Lock()
	delete(h.terminals, id)
	h.mu.Unlock()
}
