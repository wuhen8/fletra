package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshHandshake runs the SSH transport handshake with a hard deadline.
//
// ssh.NewClientConn ignores ClientConfig.Timeout: the dial deadline only
// covers the TCP connect, so a peer that accepts the socket and then stalls
// (a tarpit, a saturated bastion, a port forwarder with no backend) leaves the
// banner exchange blocked forever and the tab stuck on "connecting". Setting
// the deadline on the connection itself covers the full handshake, and a
// cancellation watcher closes the socket so a proxy command pipe is released
// as soon as the caller gives up.
//
// The watcher and the handshake settle through one mutex: once the handshake
// returns, the watcher can no longer close or re-deadline a live session.
func sshHandshake(ctx context.Context, raw net.Conn, addr string, cfg *ssh.ClientConfig, timeout time.Duration) (ssh.Conn, <-chan ssh.NewChannel, <-chan *ssh.Request, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	_ = raw.SetDeadline(time.Now().Add(timeout))

	var mu sync.Mutex
	settled := false
	release := func() bool {
		mu.Lock()
		defer mu.Unlock()
		if settled {
			return false
		}
		settled = true
		return true
	}
	if ctx != nil {
		go func() {
			<-ctx.Done()
			mu.Lock()
			if !settled {
				settled = true
				_ = raw.Close()
			}
			mu.Unlock()
		}()
	}

	// The host-key callback may wait for a person: the first-connection prompt
	// can stay open far longer than the connect timeout. Clear the deadline for
	// the duration of the prompt and re-arm it afterwards, so the timeout only
	// bounds network progress and never the user's decision.
	conf := *cfg
	check := conf.HostKeyCallback
	conf.HostKeyCallback = func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		_ = raw.SetDeadline(time.Time{})
		err := check(hostname, remote, key)
		_ = raw.SetDeadline(time.Now().Add(timeout))
		return err
	}

	cc, chans, reqs, err := ssh.NewClientConn(raw, addr, &conf)
	if !release() {
		// Cancellation won the race and closed the socket. Report the context
		// error instead of a confusing EOF from the torn-down connection.
		if err == nil {
			_ = cc.Close()
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, nil, nil, ctxErr
		}
		return nil, nil, nil, err
	}
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, nil, nil, fmt.Errorf(L("SSH 握手超时：%s 未在 %s 内完成协商"), addr, timeout)
		}
		return nil, nil, nil, err
	}
	// The session must not inherit the handshake deadline.
	_ = raw.SetDeadline(time.Time{})
	return cc, chans, reqs, nil
}
