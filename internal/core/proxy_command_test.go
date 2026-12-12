package core

import (
	"context"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestMain doubles as a tiny TCP relay when the test binary is launched as
// a ProxyCommand. The child writes no test output, so its stdout stays a
// clean SSH byte stream.
func TestMain(m *testing.M) {
	if addr := os.Getenv("FLETRA_PROXY_COMMAND_HELPER"); addr != "" {
		runProxyCommandHelper(addr)
		return
	}
	os.Exit(m.Run())
}

func runProxyCommandHelper(addr string) {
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

func TestExpandProxyCommand(t *testing.T) {
	got, err := expandProxyCommand("nc %h %p %r %% %z", HostConfig{Address: "db.example.com", Port: 2222}, "deploy")
	if err != nil {
		t.Fatal(err)
	}
	if want := "nc db.example.com 2222 deploy % %z"; got != want {
		t.Fatalf("expanded = %q, want %q", got, want)
	}
}

func TestExpandProxyCommandRejectsShellInjection(t *testing.T) {
	for _, tc := range []struct {
		name string
		host HostConfig
		user string
	}{
		{name: "host space", host: HostConfig{Address: "db;sh", Port: 22}, user: "deploy"},
		{name: "host option", host: HostConfig{Address: "-oProxyCommand=x", Port: 22}, user: "deploy"},
		{name: "host glob", host: HostConfig{Address: "[abc]", Port: 22}, user: "deploy"},
		{name: "user metachar", host: HostConfig{Address: "db", Port: 22}, user: "root$(id)"},
		{name: "empty user", host: HostConfig{Address: "db", Port: 22}, user: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := expandProxyCommand("relay %h %r", tc.host, tc.user); err == nil {
				t.Fatal("unsafe token was accepted")
			}
		})
	}
}

func TestProxyCommandCarriesStream(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the helper uses POSIX environment assignment")
	}
	target, stop := echoServer(t)
	defer stop()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := "FLETRA_PROXY_COMMAND_HELPER=" + shellQuote(target) + " " + shellQuote(exe) + " -test.run=^$"
	host := HostConfig{Address: "127.0.0.1", Port: 22, ProxyCommand: command, ProxyCommandEnabled: true}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := (&Hub{}).dialProxyCommand(ctx, host, "tester", target, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	pc, ok := conn.(*proxyCommandConn)
	if !ok {
		t.Fatalf("conn = %T", conn)
	}
	assertEcho(t, conn)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pc.done:
	case <-time.After(5 * time.Second):
		t.Fatal("proxy command process did not exit")
	}
}

func TestProxyCommandRequiresConfirmation(t *testing.T) {
	_, _, err := (&Hub{}).dialTransport(context.Background(), HostConfig{
		Name: "db", Address: "127.0.0.1", Port: 22,
		ProxyCommand: "true",
	}, time.Second, "tester")
	if err == nil || !strings.Contains(err.Error(), "尚未确认启用") {
		t.Fatalf("err = %v", err)
	}
}

func TestProxyCommandRejectsCombinedRoutes(t *testing.T) {
	_, _, err := (&Hub{}).dialTransport(context.Background(), HostConfig{
		Name: "db", Address: "127.0.0.1", Port: 22,
		ProxyCommand: "true", ProxyCommandEnabled: true, ProxyJump: "bastion",
	}, time.Second, "tester")
	if err == nil || !strings.Contains(err.Error(), "不能与跳板机") {
		t.Fatalf("err = %v", err)
	}
}

func TestProxyCommandStartupTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := (&Hub{}).dialProxyCommand(ctx, HostConfig{
		Address: "db", Port: 22, ProxyCommand: "sleep 2",
	}, "tester", "127.0.0.1:22", 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	start := time.Now()
	_, err = conn.Read(make([]byte, 1))
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("read err = %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("startup timeout took %v", elapsed)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestProxyCommandErrorIncludesStderr(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := (&Hub{}).dialProxyCommand(ctx, HostConfig{
		Address: "db", Port: 22,
		ProxyCommand: "printf 'gateway denied' >&2; exit 7",
	}, "tester", "127.0.0.1:22", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Read(make([]byte, 1))
	if err == nil || !strings.Contains(err.Error(), "gateway denied") {
		t.Fatalf("read err = %v", err)
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
