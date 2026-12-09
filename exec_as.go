package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/sshexec"
)

const (
	ExecAsUser = "user"
	ExecAsRoot = "root"
)

// execTarget is where a command runs. The login user owns the SSH
// connection. When root execution is requested and the login user is not
// root, the target wraps every command in `su - root` and feeds the saved
// root execution password on stdin. When the login user is root, root
// execution simply reuses that connection; no root password is involved.
type execTarget struct {
	client       *ssh.Client
	loginUser    string
	elevated     bool
	rootPassword string
}

func (t *execTarget) prepare(command string) (string, []byte) {
	if !t.elevated {
		return command, nil
	}
	return "su - root -c " + shellQuote(command), []byte(t.rootPassword + "\n")
}

func (t *execTarget) run(ctx context.Context, command string, onChunk func(kind string, data []byte), start time.Time, onStarted func()) (int, error) {
	wrapped, stdin := t.prepare(command)
	return sshexec.RunStarted(ctx, t.client, wrapped, stdin, onChunk, start, onStarted)
}

// runQuiet runs a short helper command and reports a non-zero status as an
// error. Its output is discarded: su's password prompt must not enter the
// task log.
func (t *execTarget) runQuiet(ctx context.Context, command string) error {
	code, err := t.run(ctx, command, func(string, []byte) {}, time.Now(), nil)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf(L("命令退出码 %d"), code)
	}
	return nil
}

// chownWork hands root-created files back to the login user so the same
// ordinary-user SFTP connection can collect results and clean the work
// directory. It must only ever be called with the work directory; callers
// copy remote results into it rather than touching paths outside.
func (t *execTarget) chownWork(ctx context.Context, user, path string) error {
	if !t.elevated || user == "" || path == "" {
		return nil
	}
	return t.runQuiet(ctx, "chown -R "+shellQuote(user)+" "+shellQuote(path))
}

// ExecClient returns the target a command should run on. The host's login
// username decides the root model: a root login runs root commands directly,
// while a non-root login elevates through su with the saved root password.
func (a *App) ExecClient(ctx context.Context, hostID, as string) (*execTarget, func(), error) {
	return a.execClient(ctx, hostID, as, false)
}

// ExecClientOnce opens a fresh connection for the whole operation and closes
// it afterwards. Orchestration uses this so a 1000-host run does not leave
// 1000 idle connections in the pool.
func (a *App) ExecClientOnce(ctx context.Context, hostID, as string) (*execTarget, func(), error) {
	return a.execClient(ctx, hostID, as, true)
}

func (a *App) execClient(ctx context.Context, hostID, as string, once bool) (*execTarget, func(), error) {
	if as == "" {
		as = ExecAsUser
	}
	if as != ExecAsUser && as != ExecAsRoot {
		return nil, nil, errors.New(L("未知的执行身份"))
	}
	host, err := a.store.Host(hostID)
	if err != nil {
		return nil, nil, err
	}
	if !hostproto.IsSSH(host.Protocol) {
		return nil, nil, errors.New(L("该主机不是 SSH 协议"))
	}
	login := auth.Resolve(a.store, host).Username
	if login == "" {
		login = host.Username
	}
	if as == ExecAsRoot && login != "root" {
		password := a.store.Vault().Get(hostRootPasswordKey(host.ID))
		if password == "" {
			return nil, nil, errors.New(L("这台主机未配置 root 执行密码。登录用户不是 root，root 执行需要 su 提权；请先在主机编辑页填写 root 执行密码。"))
		}
		if strings.ContainsAny(password, "\r\n") {
			return nil, nil, errors.New(L("root 执行密码不能包含换行"))
		}
		target, cleanup, err := a.loginTarget(ctx, hostID, once)
		if err != nil {
			return nil, nil, err
		}
		target.elevated = true
		target.rootPassword = password
		return target, cleanup, nil
	}

	target, cleanup, err := a.loginTarget(ctx, hostID, once)
	if err != nil {
		return nil, nil, err
	}
	if as == ExecAsRoot {
		target.loginUser = "root"
	}
	return target, cleanup, nil
}

func (a *App) loginTarget(ctx context.Context, hostID string, once bool) (*execTarget, func(), error) {
	if once {
		client, cleanup, err := a.hub.ClientAs(ctx, hostID, nil)
		if err != nil {
			return nil, nil, err
		}
		host, err := a.store.Host(hostID)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		user := auth.Resolve(a.store, host).Username
		return &execTarget{client: client, loginUser: user}, cleanup, nil
	}
	conn, err := a.hub.Ensure(ctx, hostID)
	if err != nil {
		return nil, nil, err
	}
	conn.mu.Lock()
	client := conn.client
	conn.mu.Unlock()
	if client == nil {
		return nil, nil, errors.New(L("未连接"))
	}
	host, err := a.store.Host(hostID)
	if err != nil {
		return nil, nil, err
	}
	user := auth.Resolve(a.store, host).Username
	return &execTarget{client: client, loginUser: user}, func() {}, nil
}

func execLogUsername(h HostSummary, as string) string {
	if as != ExecAsRoot {
		return h.Username
	}
	if h.Username == "root" || h.Username == "" {
		return "root"
	}
	return "root（su " + h.Username + "）"
}
