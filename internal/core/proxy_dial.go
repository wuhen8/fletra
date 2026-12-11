package core

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// dialOutbound opens the TCP stream to addr, through the host's SOCKS5 or
// HTTP CONNECT proxy when one is configured. ProxyJump goes on top: the
// first jump is dialed through the same proxy.
func (h *Hub) dialOutbound(ctx context.Context, host HostConfig, addr string, timeout time.Duration) (net.Conn, error) {
	kind := strings.ToLower(strings.TrimSpace(host.ProxyType))
	if kind == "" {
		conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, err
		}
		setTCPNoDelay(conn)
		return conn, nil
	}
	proxyAddr := net.JoinHostPort(host.ProxyAddress, strconv.Itoa(host.ProxyPort))
	password := host.ProxyPassword
	if password == "" && host.ID != "" {
		password = h.store.Vault().Get(hostProxyPasswordKey(host.ID))
	}
	var conn net.Conn
	var err error
	switch kind {
	case "socks5":
		conn, err = dialSOCKS5(ctx, proxyAddr, host.ProxyUsername, password, addr, timeout)
	case "http":
		conn, err = dialHTTPProxy(ctx, proxyAddr, host.ProxyUsername, password, addr, timeout)
	default:
		return nil, fmt.Errorf(L("未知的代理类型：%s"), kind)
	}
	if err != nil {
		return nil, fmt.Errorf(L("通过代理 %s 连接 %s 失败：%w"), proxyAddr, addr, err)
	}
	setTCPNoDelay(conn)
	return conn, nil
}

func dialSOCKS5(ctx context.Context, proxyAddr, user, password, target string, timeout time.Duration) (net.Conn, error) {
	var auth *xproxy.Auth
	if user != "" || password != "" {
		auth = &xproxy.Auth{User: user, Password: password}
	}
	dialer, err := xproxy.SOCKS5("tcp", proxyAddr, auth, &net.Dialer{Timeout: timeout})
	if err != nil {
		return nil, err
	}
	if cd, ok := dialer.(xproxy.ContextDialer); ok {
		return cd.DialContext(ctx, "tcp", target)
	}
	return dialer.Dial("tcp", target)
}

// bufferedConn keeps the bytes bufio read past the proxy's response.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func dialHTTPProxy(ctx context.Context, proxyAddr, user, password, target string, timeout time.Duration) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else if timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: keep-alive\r\n", target, target)
	if user != "" || password != "" {
		token := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
		fmt.Fprintf(&b, "Proxy-Authorization: Basic %s\r\n", token)
	}
	b.WriteString("\r\n")
	if _, err := io.WriteString(conn, b.String()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf(L("代理返回 %s"), resp.Status)
	}
	_ = conn.SetDeadline(time.Time{})
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: conn, r: br}, nil
	}
	return conn, nil
}
