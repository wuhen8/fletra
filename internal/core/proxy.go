package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/auth"
	"golang.org/x/crypto/ssh"
)

// dialTransport opens a TCP stream to the target. A plain host is dialed
// directly; a ProxyJump host is reached through one or more SSH servers, as
// OpenSSH's -J does. ProxyCommand runs a local program whose stdin/stdout
// carry the SSH stream.
func (h *Hub) dialTransport(ctx context.Context, host HostConfig, timeout time.Duration, loginUser string) (net.Conn, []*ssh.Client, error) {
	targetAddr := h.hostAddr(host)
	proxyCommand := strings.TrimSpace(host.ProxyCommand)
	proxyJump := strings.TrimSpace(host.ProxyJump)
	proxyType := strings.TrimSpace(host.ProxyType)
	if strings.EqualFold(proxyJump, "none") {
		proxyJump = ""
	}
	if strings.EqualFold(proxyType, "none") {
		proxyType = ""
	}
	host.ProxyJump = proxyJump
	host.ProxyType = proxyType
	if proxyCommand != "" && host.ProxyCommandEnabled {
		if proxyJump != "" || proxyType != "" {
			return nil, nil, errors.New(L("代理命令不能与跳板机或 SOCKS/HTTP 代理同时使用"))
		}
		raw, err := h.dialProxyCommand(ctx, host, loginUser, targetAddr, timeout)
		if err != nil {
			return nil, nil, fmt.Errorf(L("通过代理命令连接 %s 失败：%w"), targetAddr, err)
		}
		setTCPNoDelay(raw)
		return raw, nil, nil
	}
	// An imported command is disabled until confirmed. If the host also has a
	// jump/proxy route, the disabled command must not block that route; only
	// fail when there is no other path to the target.
	if proxyCommand != "" && proxyJump == "" && proxyType == "" {
		return nil, nil, fmt.Errorf(L("主机 %s 的代理命令尚未确认启用，请在编辑主机中勾选“启用代理命令”"), host.Name)
	}
	if proxyJump == "" {
		raw, err := h.dialOutbound(ctx, host, targetAddr, timeout)
		if err != nil {
			return nil, nil, fmt.Errorf(L("无法连接 %s：%w"), targetAddr, err)
		}
		setTCPNoDelay(raw)
		return raw, nil, nil
	}

	clients := make([]*ssh.Client, 0, 4)
	var parent *ssh.Client
	for _, spec := range splitProxyChain(proxyJump) {
		jump, err := h.resolveProxyHost(spec)
		if err != nil {
			closeProxyClients(clients)
			return nil, nil, fmt.Errorf(L("跳板机 %q 配置无效：%w"), spec, err)
		}
		// A bare user@host jump has no saved proxy of its own; the first hop
		// uses the target host's proxy settings, matching the "proxy first,
		// then jump" order promised in the editor.
		if parent == nil && strings.HasPrefix(jump.ID, "proxy:") && host.ProxyType != "" {
			jump.ProxyType = host.ProxyType
			jump.ProxyAddress = host.ProxyAddress
			jump.ProxyPort = host.ProxyPort
			jump.ProxyUsername = host.ProxyUsername
			jump.ProxyPassword = host.ProxyPassword
			if jump.ProxyPassword == "" && host.ID != "" {
				jump.ProxyPassword = h.store.Vault().Get(hostProxyPasswordKey(host.ID))
			}
		}
		client, err := h.openProxyClient(ctx, jump, parent, timeout)
		if err != nil {
			closeProxyClients(clients)
			return nil, nil, err
		}
		clients = append(clients, client)
		parent = client
	}
	if parent == nil {
		raw, err := h.dialOutbound(ctx, host, targetAddr, timeout)
		if err != nil {
			return nil, nil, fmt.Errorf(L("无法连接 %s：%w"), targetAddr, err)
		}
		setTCPNoDelay(raw)
		return raw, nil, nil
	}
	raw, err := parent.DialContext(ctx, "tcp", targetAddr)
	if err != nil {
		closeProxyClients(clients)
		return nil, nil, fmt.Errorf(L("通过跳板机连接 %s 失败：%w"), targetAddr, err)
	}
	setTCPNoDelay(raw)
	return raw, clients, nil
}

// SSH carries many small request/response packets. Leaving Nagle on makes
// each SFTP round trip wait for a delayed ACK, which is especially visible on
// high-latency links.
func setTCPNoDelay(conn net.Conn) {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
}

func splitProxyChain(spec string) []string {
	parts := strings.Split(spec, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || strings.EqualFold(p, "none") {
			continue
		}
		out = append(out, p)
	}
	return out
}

// resolveProxyHost uses a configured host when ProxyJump names one, otherwise
// parses OpenSSH's [user@]host[:port] form and applies the default
// credentials.
func (h *Hub) resolveProxyHost(spec string) (HostConfig, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return HostConfig{}, fmt.Errorf("%s", L("跳板机为空"))
	}
	for _, hc := range h.store.Hosts() {
		if strings.EqualFold(hc.Name, spec) || strings.EqualFold(hc.ID, spec) {
			return hc, nil
		}
	}
	user, host, port, err := parseProxySpec(spec)
	if err != nil {
		return HostConfig{}, err
	}
	if user == "" {
		user = auth.DefaultCredentialUsername(h.store)
		if user == "" {
			user = localSSHUser()
		}
	}
	return HostConfig{
		ID: "proxy:" + spec, Name: spec, Address: host, Port: port,
		Username: user, AuthMode: AuthAuto,
	}, nil
}

func parseProxySpec(spec string) (user, host string, port int, err error) {
	spec = strings.TrimPrefix(strings.TrimSpace(spec), "ssh://")
	if strings.Contains(spec, "@") {
		i := strings.LastIndex(spec, "@")
		user, spec = spec[:i], spec[i+1:]
	}
	host, port = spec, 22
	if strings.HasPrefix(spec, "[") {
		if hostPart, portPart, splitErr := net.SplitHostPort(spec); splitErr == nil {
			host = hostPart
			port, err = strconv.Atoi(portPart)
		} else if strings.HasSuffix(spec, "]") {
			host = strings.TrimSuffix(strings.TrimPrefix(spec, "["), "]")
		} else {
			err = splitErr
		}
	} else if strings.Contains(spec, ":") {
		var portPart string
		host, portPart, err = net.SplitHostPort(spec)
		if err == nil {
			port, err = strconv.Atoi(portPart)
		}
	}
	if err != nil {
		return "", "", 0, fmt.Errorf(L("跳板机地址格式应为 user@host:port：%w"), err)
	}
	if host == "" || port < 1 || port > 65535 {
		return "", "", 0, fmt.Errorf("%s", L("跳板机地址格式应为 user@host:port"))
	}
	return user, host, port, nil
}

func (h *Hub) openProxyClient(ctx context.Context, jump HostConfig, parent *ssh.Client, timeout time.Duration) (*ssh.Client, error) {
	plan, err := auth.BuildPlan(h.store, jump)
	if err != nil {
		return nil, fmt.Errorf(L("跳板机 %s 凭据不可用：%w"), jump.Name, err)
	}
	addr := h.hostAddr(jump)
	var raw net.Conn
	proxyCommand := strings.TrimSpace(jump.ProxyCommand)
	if proxyCommand != "" && jump.ProxyCommandEnabled {
		if strings.TrimSpace(jump.ProxyJump) != "" || strings.TrimSpace(jump.ProxyType) != "" {
			return nil, errors.New(L("跳板机的代理命令不能与跳板机或 SOCKS/HTTP 代理同时使用"))
		}
		if parent != nil {
			return nil, fmt.Errorf(L("多级跳板链中的非首级跳板机 %s 不能使用代理命令"), jump.Name)
		}
		raw, err = h.dialProxyCommand(ctx, jump, plan.Username, addr, timeout)
		if err != nil {
			return nil, fmt.Errorf(L("通过代理命令连接跳板机 %s 失败：%w"), addr, err)
		}
	} else if parent != nil {
		raw, err = parent.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, fmt.Errorf(L("通过上一级跳板机连接 %s 失败：%w"), addr, err)
		}
	} else {
		if proxyCommand != "" && strings.TrimSpace(jump.ProxyJump) == "" && strings.TrimSpace(jump.ProxyType) == "" {
			return nil, fmt.Errorf(L("跳板机 %s 的代理命令尚未确认启用"), jump.Name)
		}
		raw, err = h.dialOutbound(ctx, jump, addr, timeout)
		if err != nil {
			return nil, fmt.Errorf(L("无法连接跳板机 %s：%w"), addr, err)
		}
	}
	cfg := &ssh.ClientConfig{
		User:            plan.Username,
		Auth:            plan.Methods,
		HostKeyCallback: h.hostKeyCallback(ctx, jump),
		Timeout:         timeout,
		ClientVersion:   "SSH-2.0-Fletra_0.2",
	}
	cc, chans, reqs, err := sshHandshake(ctx, raw, addr, cfg, timeout)
	if err != nil {
		_ = raw.Close()
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, fmt.Errorf(L("登录跳板机 %s 失败：%s（%w）"), addr, authFailureHint(plan), err)
		}
		return nil, fmt.Errorf(L("登录跳板机 %s 失败：%w"), addr, err)
	}
	return ssh.NewClient(cc, chans, reqs), nil
}

func closeProxyClients(clients []*ssh.Client) {
	for i := len(clients) - 1; i >= 0; i-- {
		_ = clients[i].Close()
	}
}
