package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/auth"
)

// Batch runs work on many hosts at once.
type Batch struct {
	app *App
}

func (b *Batch) concurrency() int {
	n := b.app.Store.Settings().Concurrency
	if n < 1 {
		n = 8
	}
	if n > 32 {
		n = 32
	}
	return n
}

// Connect logs in to every host, in parallel, and streams one result per
// host as it completes.
func (b *Batch) Connect(ctx context.Context, hostIDs []string, override *auth.Override, results *mygo.Channel[ConnectResult]) error {
	return b.connectAll(ctx, hostIDs, override, results.Send)
}

func (b *Batch) connectAll(ctx context.Context, hostIDs []string, override *auth.Override, emit func(ConnectResult) error) error {
	ids, err := checkIDs(b.app, hostIDs)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sendErr atomic.Bool
	send := func(r ConnectResult) {
		if sendErr.Load() {
			return
		}
		if err := emit(r); err != nil {
			sendErr.Store(true)
			cancel()
		}
	}
	sem := make(chan struct{}, b.concurrency())
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-runCtx.Done():
				return
			}
			defer func() { <-sem }()
			send(b.app.Hub.ConnectWith(runCtx, id, override))
		}(id)
	}
	wg.Wait()
	return nil
}

// Exec runs a command on every host and streams its output.
func (b *Batch) Exec(ctx context.Context, hostIDs []string, command string, events *mygo.Channel[ExecEvent]) error {
	return b.execAll(ctx, hostIDs, command, events.Send)
}

func (b *Batch) execAll(ctx context.Context, hostIDs []string, command string, emit func(ExecEvent) error) error {
	return b.execAllAs(ctx, hostIDs, command, ExecAsUser, emit)
}

func (b *Batch) execAllAs(ctx context.Context, hostIDs []string, command, as string, emit func(ExecEvent) error) error {
	ids, err := checkIDs(b.app, hostIDs)
	if err != nil {
		return err
	}
	if command == "" {
		return errors.New(L("请输入要执行的命令"))
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sendErr atomic.Bool
	send := func(ev ExecEvent) {
		if sendErr.Load() {
			return
		}
		if err := emit(ev); err != nil {
			sendErr.Store(true)
			cancel()
		}
	}
	for _, id := range ids {
		send(ExecEvent{HostID: id, Kind: "start"})
	}
	sem := make(chan struct{}, b.concurrency())
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-runCtx.Done():
				return
			}
			defer func() { <-sem }()
			start := time.Now()
			target, cleanup, err := b.app.ExecClient(runCtx, id, as)
			if err != nil {
				send(ExecEvent{HostID: id, Kind: "error", Error: err.Error(), DurationMs: time.Since(start).Milliseconds()})
				return
			}
			defer cleanup()
			code, err := target.Run(runCtx, command, func(kind string, data []byte) {
				send(ExecEvent{
					HostID: id,
					Kind:   kind,
					Data:   base64.StdEncoding.EncodeToString(data),
				})
			}, start, nil)
			if err != nil {
				send(ExecEvent{HostID: id, Kind: "error", Error: err.Error(), DurationMs: time.Since(start).Milliseconds()})
				return
			}
			send(ExecEvent{HostID: id, Kind: "exit", ExitCode: code, DurationMs: time.Since(start).Milliseconds()})
		}(id)
	}
	wg.Wait()
	return nil
}

// Upload copies local files or folders to remoteDir on every host. It keeps
// the historical overwrite behavior; interactive callers use
// uploadAllWithOverwrite so an accidental overwrite can be refused.
func (b *Batch) Upload(ctx context.Context, hostIDs []string, remoteDir string, localPaths []string, events *mygo.Channel[UploadEvent]) error {
	return b.uploadAll(ctx, hostIDs, remoteDir, localPaths, events.Send)
}

func (b *Batch) uploadAll(ctx context.Context, hostIDs []string, remoteDir string, localPaths []string, emit func(UploadEvent) error) error {
	return b.uploadAllWithOverwrite(ctx, hostIDs, remoteDir, localPaths, true, emit)
}

func (b *Batch) uploadAllWithOverwrite(ctx context.Context, hostIDs []string, remoteDir string, localPaths []string, overwrite bool, emit func(UploadEvent) error) error {
	ids, err := checkIDs(b.app, hostIDs)
	if err != nil {
		return err
	}
	plan, err := buildUploadPlan(localPaths, remoteDir)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sendErr atomic.Bool
	send := func(ev UploadEvent) {
		if sendErr.Load() {
			return
		}
		if err := emit(ev); err != nil {
			sendErr.Store(true)
			cancel()
		}
	}
	for _, id := range ids {
		send(UploadEvent{HostID: id, Kind: "start", Total: len(plan)})
	}
	sem := make(chan struct{}, b.concurrency())
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-runCtx.Done():
				return
			}
			defer func() { <-sem }()
			files := &Files{app: b.app}
			client, owned, err := files.openTransferClient(runCtx, id)
			if err != nil {
				send(UploadEvent{HostID: id, Kind: "error", Error: err.Error()})
				return
			}
			if owned {
				defer client.Close()
			}
			if !overwrite {
				conflicts, checkErr := uploadConflictsWithClient(runCtx, client, remoteDir, localPaths)
				if checkErr != nil {
					send(UploadEvent{HostID: id, Kind: "error", Error: checkErr.Error()})
					return
				}
				if len(conflicts) > 0 {
					names := make([]string, 0, 4)
					for i, c := range conflicts {
						if i == 3 {
							names = append(names, fmt.Sprintf(L("等 %d 项"), len(conflicts)))
							break
						}
						names = append(names, c.Name)
					}
					send(UploadEvent{HostID: id, Kind: "error", Error: fmt.Sprintf(
						L("远端已存在同名目标：%s；勾选“覆盖远端同名文件”后可重试"), strings.Join(names, ", "))})
					return
				}
			}
			for i := range plan {

				item := plan[i]
				send(UploadEvent{HostID: id, Kind: "file", File: item.Remote, Index: i + 1, Total: len(plan), Size: item.Size})
				var last time.Time
				err := copyLocalToRemote(runCtx, client, item.Local, item.Remote, func(sent, size int64) {
					if time.Since(last) < 120*time.Millisecond && sent != size {
						return
					}
					last = time.Now()
					send(UploadEvent{HostID: id, Kind: "progress", File: item.Remote, Index: i + 1, Total: len(plan), Sent: sent, Size: size})
				})
				if err != nil {
					send(UploadEvent{HostID: id, Kind: "error", File: item.Remote, Index: i + 1, Total: len(plan), Error: err.Error()})
					return
				}
			}
			send(UploadEvent{HostID: id, Kind: "done", Total: len(plan)})
		}(id)
	}
	wg.Wait()
	return nil
}

func checkIDs(app *App, hostIDs []string) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	for _, id := range hostIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New(L("请至少选择一台主机"))
	}
	for _, id := range ids {
		if _, err := app.Store.Host(id); err != nil {
			return nil, fmt.Errorf(L("主机 %s 不存在"), id)
		}
	}
	return ids, nil
}
