package core

import (
	"bufio"
	"context"
	"encoding/base64"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func echoServer(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func proxyHost(addr string) HostConfig {
	host, port, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(port)
	return HostConfig{ProxyAddress: host, ProxyPort: p}
}

func assertEcho(t *testing.T, conn net.Conn) {
	t.Helper()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestDialHTTPProxy(t *testing.T) {
	target, stopTarget := echoServer(t)
	defer stopTarget()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	gotAuth := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		line, _ := br.ReadString('\n')
		auth := ""
		for {
			h, err := br.ReadString('\n')
			if err != nil {
				return
			}
			if h == "\r\n" {
				break
			}
			if strings.HasPrefix(strings.ToLower(h), "proxy-authorization:") {
				auth = strings.TrimSpace(strings.SplitN(h, ":", 2)[1])
			}
		}
		gotAuth <- auth
		if !strings.HasPrefix(line, "CONNECT "+target+" ") {
			return
		}
		up, err := net.Dial("tcp", target)
		if err != nil {
			return
		}
		defer up.Close()
		if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		go io.Copy(up, br)
		io.Copy(c, up)
	}()
	host := proxyHost(ln.Addr().String())
	host.ProxyType = "http"
	host.ProxyUsername = "user"
	conn, err := (&Hub{}).dialOutbound(context.Background(), host, target, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:")); <-gotAuth != want {
		t.Fatalf("proxy auth = %q, want %q", <-gotAuth, want)
	}
	assertEcho(t, conn)
}

func TestDialSOCKS5Proxy(t *testing.T) {
	target, stopTarget := echoServer(t)
	defer stopTarget()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		head := make([]byte, 2)
		if _, err := io.ReadFull(c, head); err != nil {
			return
		}
		methods := make([]byte, int(head[1]))
		if _, err := io.ReadFull(c, methods); err != nil {
			return
		}
		if _, err := c.Write([]byte{5, 0}); err != nil {
			return
		}
		req := make([]byte, 4)
		if _, err := io.ReadFull(c, req); err != nil || req[0] != 5 || req[1] != 1 {
			return
		}
		var host string
		switch req[3] {
		case 1:
			ip := make([]byte, 4)
			io.ReadFull(c, ip)
			host = net.IP(ip).String()
		case 3:
			n := make([]byte, 1)
			io.ReadFull(c, n)
			name := make([]byte, int(n[0]))
			io.ReadFull(c, name)
			host = string(name)
		default:
			return
		}
		p := make([]byte, 2)
		io.ReadFull(c, p)
		addr := net.JoinHostPort(host, strconv.Itoa(int(p[0])<<8|int(p[1])))
		up, err := net.Dial("tcp", addr)
		if err != nil {
			return
		}
		defer up.Close()
		if _, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
			return
		}
		go io.Copy(up, c)
		io.Copy(c, up)
	}()
	host := proxyHost(ln.Addr().String())
	host.ProxyType = "socks5"
	conn, err := (&Hub{}).dialOutbound(context.Background(), host, target, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	assertEcho(t, conn)
}
