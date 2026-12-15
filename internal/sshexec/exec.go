package sshexec

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/wuhen8/fletra/internal/i18n"
)

// Run runs a command and streams its output. The exit code is
// returned even when the command exits non-zero; err reports a failure to
// start or a broken connection.
func Run(ctx context.Context, client *ssh.Client, command string, onChunk func(kind string, data []byte), start time.Time) (int, error) {
	return RunStarted(ctx, client, command, nil, onChunk, start, nil)
}

// RunStarted is Run with a callback fired only after the
// remote command was accepted by Start. Orchestration uses it to distinguish
// "executed but failed" from "never executed".
func RunStarted(ctx context.Context, client *ssh.Client, command string, stdin []byte, onChunk func(kind string, data []byte), start time.Time, onStarted func()) (int, error) {
	sess, err := client.NewSession()
	if err != nil {
		return -1, err
	}
	defer sess.Close()
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		return -1, err
	}
	if len(stdin) > 0 {
		sess.Stdin = bytes.NewReader(stdin)
	}
	if err := sess.Start(command); err != nil {
		return -1, err
	}
	if onStarted != nil {
		onStarted()
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Signal(ssh.SIGKILL)
			_ = sess.Close()
		case <-done:
		}
	}()
	defer close(done)
	var wg sync.WaitGroup
	// Stdout and stderr are drained by two goroutines. Callbacks commonly
	// append to a shared buffer, so serialize them here instead of requiring
	// every caller to invent its own lock.
	var chunkMu sync.Mutex
	read := func(r io.Reader, kind string) {
		defer wg.Done()
		buf := make([]byte, 16*1024)
		for {
			n, readErr := r.Read(buf)
			if n > 0 && onChunk != nil {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				chunkMu.Lock()
				// A panic in a consumer callback would otherwise crash the
				// whole process: panics do not stay inside their goroutine.
				func() {
					defer func() { _ = recover() }()
					onChunk(kind, chunk)
				}()
				chunkMu.Unlock()
			}
			if readErr != nil {
				return
			}
		}
	}
	wg.Add(2)
	go read(stdout, "stdout")
	go read(stderr, "stderr")
	wg.Wait()
	waitErr := sess.Wait()
	if ctx.Err() != nil {
		return -1, errors.New(i18n.L("已取消"))
	}
	if waitErr == nil {
		return 0, nil
	}
	var exitErr *ssh.ExitError
	if errors.As(waitErr, &exitErr) {
		code := exitErr.ExitStatus()
		if code < 0 {
			code = 1
		}
		return code, nil
	}
	return -1, waitErr
}
