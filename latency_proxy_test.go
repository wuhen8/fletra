package main

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// latencyProxy adds a fixed one-way delay to every stream chunk. It is a
// coarse stand-in for a WAN link: each SSH/SFTP request/response pair pays
// roughly one RTT. It is test-only and never linked into the app.
type latencyProxy struct {
	ln     net.Listener
	target string
	delay  time.Duration
	wg     sync.WaitGroup
	conns  sync.Map
}

func startLatencyProxy(t *testing.T, target string, rtt time.Duration) *latencyProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &latencyProxy{ln: ln, target: target, delay: rtt / 2}
	go p.accept()
	t.Cleanup(func() {
		_ = ln.Close()
		p.conns.Range(func(k, _ any) bool {
			_ = k.(net.Conn).Close()
			return true
		})
		p.wg.Wait()
	})
	return p
}

func (p *latencyProxy) port() int { return p.ln.Addr().(*net.TCPAddr).Port }

func (p *latencyProxy) accept() {
	for {
		client, err := p.ln.Accept()
		if err != nil {
			return
		}
		upstream, err := net.Dial("tcp", p.target)
		if err != nil {
			_ = client.Close()
			continue
		}
		p.conns.Store(client, struct{}{})
		p.conns.Store(upstream, struct{}{})
		p.wg.Add(2)
		go func() {
			defer p.wg.Done()
			p.pipe(upstream, client)
			_ = upstream.Close()
			_ = client.Close()
			p.conns.Delete(client)
			p.conns.Delete(upstream)
		}()
		go func() {
			defer p.wg.Done()
			p.pipe(client, upstream)
			_ = client.Close()
			_ = upstream.Close()
			p.conns.Delete(client)
			p.conns.Delete(upstream)
		}()
	}
}

func (p *latencyProxy) pipe(dst, src net.Conn) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			time.Sleep(p.delay)
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			if err != io.EOF {
				return
			}
			return
		}
	}
}
