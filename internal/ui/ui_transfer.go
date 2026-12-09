package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

const (
	transferQueued     = "queued"
	transferRunning    = "running"
	transferPausing    = "pausing"
	transferPaused     = "paused"
	transferCancelling = "cancelling"
	transferCancelled  = "cancelled"
	transferDone       = "done"
	transferFailed     = "failed"

	transferUpload   = "upload"
	transferDownload = "download"
	transferFolder   = "folder"

	// Two channels per host keeps a folder upload from starving an
	// interactive download without turning one queue into a server-wide
	// flood. Different hosts still run independently.
	transferPerHost = 2
	// A server that accepts bytes and then stops answering must not hang a
	// transfer forever. Any progress resets this; pause and cancel opt out.
	transferStallTimeout = 2 * time.Minute
)

// transferControl is the only mutable bridge between the window and a
// running transfer goroutine. The UI writes pause/cancel flags; the worker
// reads them between chunks without touching task fields owned by the UI.
type transferControl struct {
	paused    atomic.Bool
	cancelled atomic.Bool

	cancelMu sync.Mutex
	cancel   context.CancelFunc
}

func (c *transferControl) setCancel(fn context.CancelFunc) {
	if c == nil {
		return
	}
	c.cancelMu.Lock()
	c.cancel = fn
	c.cancelMu.Unlock()
}

func (c *transferControl) stop() {
	if c == nil {
		return
	}
	c.cancelled.Store(true)
	c.cancelMu.Lock()
	fn := c.cancel
	c.cancelMu.Unlock()
	if fn != nil {
		fn()
	}
}

type transferTask struct {
	ID        int
	Kind      string
	HostID    string
	Protocol  string
	Session   string
	ConnKey   string
	HostName  string
	Title     string
	RemoteDir string
	LocalPath string
	Paths     []string
	Status    string
	Err       string
	Started   time.Time
	DoneAt    time.Time

	Total      int64
	Done       int64
	SpeedBPS   int64
	ETA        time.Duration
	Current    string
	SampleAt   time.Time
	SampleDone int64

	Control *transferControl
	State   *TransferState

	TempRemote string
	TempLocal  string
}

func (d *desk) enqueueUpload(h HostSummary, dir string, paths []string) {
	for _, p := range paths {
		name := filepath.Base(p)
		d.transfers = append(d.transfers, &transferTask{
			ID:        d.nextTransferID(),
			Kind:      transferUpload,
			HostID:    h.ID,
			Protocol:  h.Protocol,
			Session:   d.filesSession,
			ConnKey:   d.filesKey,
			HostName:  h.Name,
			Title:     name,
			RemoteDir: dir,
			Paths:     []string{p},
			Status:    transferQueued,
			State:     newTransferState(),
		})
	}
	d.pumpTransfers()
	d.saveTransferQueue()
}

func (d *desk) enqueueDownload(h HostSummary, title, remotePath, localPath string, folder bool) {
	kind := transferDownload
	if folder {
		kind = transferFolder
	}
	d.transfers = append(d.transfers, &transferTask{
		ID:        d.nextTransferID(),
		Kind:      kind,
		HostID:    h.ID,
		Protocol:  h.Protocol,
		HostName:  h.Name,
		Title:     title,
		LocalPath: localPath,
		Paths:     []string{remotePath},
		Status:    transferQueued,
		State:     newTransferState(),
	})
	d.pumpTransfers()
	d.saveTransferQueue()
}

func (d *desk) nextTransferID() int {
	d.transferSeq++
	return d.transferSeq
}

func (d *desk) pumpTransfers() {
	if d.transferHold {
		d.refreshTransferActivity()
		return
	}
	active := map[string]int{}
	for _, t := range d.transfers {
		// A paused folder ZIP keeps its SFTP channel and zip writer open so
		// it can continue in place; count it against the per-host limit.
		if transferActiveStatus(t.Status) || (t.Status == transferPaused && t.Control != nil && t.Kind == transferFolder) {
			active[t.HostID]++
		}
	}
	for _, t := range d.transfers {
		if t.Status != transferQueued {
			continue
		}
		if active[t.HostID] >= transferPerHost {
			continue
		}
		if t.State == nil {
			t.State = newTransferState()
		}
		t.Status = transferRunning
		t.Err = ""
		t.Started = time.Now()
		t.DoneAt = time.Time{}
		t.SampleAt = time.Now()
		t.SampleDone = t.Done
		t.Control = &transferControl{}
		active[t.HostID]++
		go d.runTransfer(t)
	}
	d.refreshTransferActivity()
	d.saveTransferQueue()
}

func (d *desk) runTransfer(t *transferTask) {
	ctx, cancel := context.WithCancel(context.Background())
	ctrl := t.Control
	if ctrl == nil {
		ctrl = &transferControl{}
		t.Control = ctrl
	}
	ctrl.setCancel(cancel)
	lastActivity := atomic.Int64{}
	lastActivity.Store(time.Now().UnixNano())
	var timedOut atomic.Bool
	watchdogDone := make(chan struct{})
	if transferCanPause(t) {
		go func() {
			defer d.recoverBackground("ui_transfer")
			defer close(watchdogDone)
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if ctrl.paused.Load() || ctrl.cancelled.Load() {
						continue
					}
					last := time.Unix(0, lastActivity.Load())
					if time.Since(last) >= transferStallTimeout {
						timedOut.Store(true)
						cancel()
						return
					}
				}
			}
		}()
	} else {
		close(watchdogDone)
	}

	files := NewFilesAt(d.app, t.ConnKey)
	var lastEmit time.Time
	cb := transferCallbacks{
		Check: func() error {
			if ctrl.cancelled.Load() {
				return errTransferCancelled
			}
			if ctrl.paused.Load() {
				if t.Kind != transferFolder {
					return errTransferPaused
				}
				// A folder ZIP is paused in place: keeping the zip.Writer and
				// SFTP channel open is the only way to resume the same archive
				// without rewriting what has already been downloaded.
				d.update(func() {
					if t.Status == transferPausing {
						t.Status = transferPaused
						t.SpeedBPS = 0
						t.ETA = 0
						d.refreshTransferActivity()
						d.saveTransferQueue()
					}
				})
				for ctrl.paused.Load() && !ctrl.cancelled.Load() {
					time.Sleep(50 * time.Millisecond)
				}
				if ctrl.cancelled.Load() {
					return errTransferCancelled
				}
				d.update(func() {
					if t.Status == transferPaused {
						t.Status = transferRunning
						t.SampleAt = time.Now()
						t.SampleDone = t.Done
						d.refreshTransferActivity()
						d.saveTransferQueue()
					}
				})
				return ctx.Err()
			}
			return ctx.Err()
		},
		Progress: func(done, total int64, current string) {
			lastActivity.Store(time.Now().UnixNano())
			if time.Since(lastEmit) < 100*time.Millisecond && (total <= 0 || done < total) {
				return
			}
			lastEmit = time.Now()
			d.update(func() {
				if t.Status != transferRunning && t.Status != transferPausing {
					return
				}
				t.Done = done
				if total > 0 {
					t.Total = total
				}
				t.Current = current
				now := time.Now()
				if !t.SampleAt.IsZero() {
					elapsed := now.Sub(t.SampleAt)
					if elapsed >= 200*time.Millisecond {
						delta := done - t.SampleDone
						if delta < 0 {
							delta = 0
						}
						t.SpeedBPS = int64(float64(delta) / elapsed.Seconds())
						t.SampleAt = now
						t.SampleDone = done
					}
				} else {
					t.SampleAt = now
					t.SampleDone = done
				}
				if t.Total > 0 {
					remaining := t.Total - t.Done
					if remaining > 0 && t.SpeedBPS > 0 {
						t.ETA = time.Duration(float64(remaining) / float64(t.SpeedBPS) * float64(time.Second))
					} else {
						t.ETA = 0
					}
				}
			})
		},
		Temp: func(remote, local string) {
			d.update(func() {
				t.TempRemote = remote
				t.TempLocal = local
			})
		},
	}

	var err error
	switch t.Kind {
	case transferUpload:
		var report UploadReport
		report, err = files.UploadPathsManaged(ctx, t.HostID, t.RemoteDir, t.Paths, t.ID, t.State, cb)
		if err == nil && len(report.Failed) > 0 {
			err = fmt.Errorf(L("%d 个文件上传失败"), len(report.Failed))
		}
	case transferDownload:
		err = files.DownloadFileManaged(ctx, t.HostID, t.Paths[0], t.LocalPath, t.ID, t.State, cb)
	case transferFolder:
		err = files.DownloadFolderManaged(ctx, t.HostID, t.Paths[0], t.LocalPath, cb)
	default:
		err = errors.New(L("未知的传输类型"))
	}
	cancel()
	<-watchdogDone

	d.update(func() {
		d.finishTransfer(t, err, ctrl, timedOut.Load())
	})
}

func (d *desk) finishTransfer(t *transferTask, err error, ctrl *transferControl, timedOut bool) {
	t.DoneAt = time.Now()
	switch {
	case err == nil:
		t.Status = transferDone
		t.Err = ""
		t.Current = ""
		if t.Total > 0 {
			t.Done = t.Total
		}
		t.TempRemote = ""
		t.TempLocal = ""
		t.SpeedBPS = 0
		t.ETA = 0
		t.DoneAt = time.Now()
	case errors.Is(err, errTransferPaused):
		t.Status = transferPaused
		t.Err = ""
		t.SpeedBPS = 0
		t.ETA = 0
	case errors.Is(err, errTransferCancelled) || (ctrl != nil && ctrl.cancelled.Load()):
		t.Status = transferCancelled
		t.Err = ""
		t.Current = ""
		d.discardTransferParts(t)
		t.TempRemote = ""
		t.TempLocal = ""
		t.SpeedBPS = 0
		t.ETA = 0
	case timedOut:
		t.Status = transferFailed
		t.Err = L("传输停滞超过 2 分钟，已中断；重试会从断点继续。")
		t.SpeedBPS = 0
		t.ETA = 0
	default:
		t.Status = transferFailed
		if err != nil {
			t.Err = err.Error()
		}
		t.SpeedBPS = 0
		t.ETA = 0
	}
	if t.Status == transferDone {
		if t.Kind == transferUpload {
			d.invalidateDirectoryCache(t.HostID)
			if d.filesHost == t.HostID && d.filesSession == t.Session && d.sidePanel == sidePanelFiles {
				d.loadFiles(t.HostID, t.RemoteDir)
			}
		}
		if d.filesHost == t.HostID && d.filesSession == t.Session && t.Kind != transferUpload && d.sidePanel == sidePanelFiles {
			d.loadFiles(t.HostID, d.filesDir)
		}
	}
	d.refreshTransferActivity()
	d.pumpTransfers()
	d.saveTransferQueue()
}

func transferActiveStatus(status string) bool {
	switch status {
	case transferRunning, transferPausing, transferCancelling:
		return true
	}
	return false
}

func (d *desk) refreshTransferActivity() {
	active := 0
	unfinished := false
	for _, t := range d.transfers {
		if transferActiveStatus(t.Status) {
			active++
		}
		switch t.Status {
		case transferQueued, transferRunning, transferPausing, transferPaused, transferCancelling:
			unfinished = true
		}
	}
	d.transferRunning = unfinished
	d.fileBusy = ""
	if active == 0 {
		return
	}
	for _, t := range d.transfers {
		if transferActiveStatus(t.Status) {
			if active == 1 {
				d.fileBusy = transferBusyText(t)
			} else {
				d.fileBusy = fmt.Sprintf(L("%d 项传输中"), active)
			}
			return
		}
	}
}

func transferBusyText(t *transferTask) string {
	switch t.Kind {
	case transferUpload:
		return L("正在上传 ") + t.Title + "…"
	case transferDownload:
		return L("正在下载 ") + t.Title + "…"
	case transferFolder:
		return L("正在打包下载 ") + t.Title + "…"
	}
	return L("正在传输…")
}

func (d *desk) pauseTransfer(t *transferTask) {
	if t.Status != transferRunning || !transferCanPause(t) {
		return
	}
	// pausing keeps the row active until the worker reaches its next
	// checkpoint, so a third transfer cannot start in the meantime.
	t.Status = transferPausing
	if t.Control != nil {
		t.Control.paused.Store(true)
	}
	d.refreshTransferActivity()
	d.saveTransferQueue()
}

func (d *desk) resumeTransfer(t *transferTask) {
	if t.Status != transferPaused {
		return
	}
	if t.Kind == transferFolder && t.Control != nil {
		// The worker is sleeping inside the zip stream; wake it rather than
		// starting a second transfer for the same task.
		t.Control.paused.Store(false)
		t.Status = transferRunning
		t.Err = ""
		t.SampleAt = time.Now()
		t.SampleDone = t.Done
		d.refreshTransferActivity()
		d.saveTransferQueue()
		return
	}
	t.Status = transferQueued
	t.Err = ""
	t.Control = nil
	d.pumpTransfers()
	d.saveTransferQueue()
}

func (d *desk) cancelTransfer(t *transferTask) {
	switch t.Status {
	case transferQueued:
		t.Status = transferCancelled
		t.DoneAt = time.Now()
		t.Err = ""
	case transferPaused:
		if t.Kind == transferFolder && t.Control != nil {
			// Let the sleeping worker unwind and remove the partial ZIP.
			t.Status = transferCancelling
			t.Control.stop()
			break
		}
		t.Status = transferCancelled
		t.DoneAt = time.Now()
		t.Err = ""
		d.discardTransferParts(t)
	case transferFailed:
		t.Status = transferCancelled
		t.DoneAt = time.Now()
		t.Err = ""
		d.discardTransferParts(t)
	case transferRunning, transferPausing:
		t.Status = transferCancelling
		if t.Control != nil {
			t.Control.stop()
		}
	}
	d.refreshTransferActivity()
	d.saveTransferQueue()
}

func (d *desk) retryTransfer(t *transferTask) {
	if t.Status != transferFailed && t.Status != transferCancelled {
		return
	}
	if t.Status == transferCancelled {
		t.State.Reset()
		t.Done = 0
		t.Total = 0
		t.Current = ""
	}
	t.Status = transferQueued
	t.Err = ""
	t.DoneAt = time.Time{}
	t.Control = nil
	d.pumpTransfers()
	d.saveTransferQueue()
}

func transferCanPause(t *transferTask) bool {
	// FTP has no reliable way to keep a data connection alive through an
	// indefinite pause. SFTP folder ZIPs pause in place: the worker keeps the
	// zip writer and channel open, so the same archive continues.
	return hostproto.NormalizeProtocol(t.Protocol) != ProtocolFTP
}

func (d *desk) discardTransferParts(t *transferTask) {
	remote, local := t.TempRemote, t.TempLocal
	t.TempRemote = ""
	t.TempLocal = ""
	if remote == "" && local == "" {
		return
	}
	hostID, connKey := t.HostID, t.ConnKey
	go func() {
		defer d.recoverBackground("transfer.discard-parts")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		NewFilesAt(d.app, connKey).RemoveTransferParts(ctx, hostID, []string{remote}, []string{local})
	}()
}

func (d *desk) clearFinishedTransfers() {
	kept := d.transfers[:0]
	for _, t := range d.transfers {
		switch t.Status {
		case transferQueued, transferRunning, transferPausing, transferPaused, transferCancelling:
			kept = append(kept, t)
		default:
			d.discardTransferParts(t)
		}
	}
	d.transfers = kept
	d.refreshTransferActivity()
	d.saveTransferQueue()
}

func (d *desk) transferQueueReserve() float32 {
	if len(d.transfers) == 0 {
		return 0
	}
	return transferQueueScrollHeight(len(d.transfers)) + 38
}

func transferQueueScrollHeight(n int) float32 {
	h := float32(n)*72 + 8
	if h < 64 {
		h = 64
	}
	if h > 280 {
		h = 280
	}
	return h
}

func (d *desk) transferQueueView(c *ui.Context, h HostSummary, pinned bool) {
	t := c.Theme()
	if len(d.transfers) == 0 {
		return
	}
	active := 0
	for _, task := range d.transfers {
		if transferActiveStatus(task.Status) {
			active++
		}
	}
	card := ui.Column(c).Gap(0).Radius(12).Background(t.Surface).Border(1, t.Border)
	if pinned {
		card.Absolute().Left(0).Right(0).Bottom(8)
	}
	card.Children(func() {
		ui.Row(c).Padding(7, 9).Gap(6).AlignItems(ui.Center).Background(t.SurfaceHover).Radius(11, 11, 0, 0).Children(func() {
			ui.Icon(c, iconTransfer).Size(13, 13).TextColor(t.Accent)
			ui.Text(c, L("传输队列")).FontSize(11).Bold()
			if active > 0 {
				ui.Text(c, fmt.Sprintf(L("%d 项进行中"), active)).FontSize(10).TextColor(t.TextMuted)
			}
			ui.Row(c).Grow(1)
			if ui.Button(c, L("清理记录")).Clicked() {
				d.clearFinishedTransfers()
			}
		})
		ui.Scroll(c).Height(transferQueueScrollHeight(len(d.transfers))).Children(func() {
			for _, task := range d.transfers {
				d.transferQueueRow(c, task, h)
			}
		})
	})
}

func (d *desk) transferQueueRow(c *ui.Context, task *transferTask, current HostSummary) {
	t := c.Theme()
	col := ui.Column(c).Gap(3).Padding(7, 9, 7, 9).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			statusDot(c, transferStatusKey(task.Status), 5)
			ui.Column(c).Gap(1).Grow(1).Children(func() {
				ui.Text(c, task.Title).FontSize(10).Bold().SingleLine()
				line := transferKindLabel(task.Kind)
				if task.HostID != current.ID && task.HostName != "" {
					line = task.HostName + " · " + line
				}
				if task.Kind == transferUpload {
					line += " → " + task.RemoteDir
				} else if task.LocalPath != "" {
					line += " → " + filepath.Base(task.LocalPath)
				}
				ui.Text(c, line).FontSize(9).TextColor(t.TextMuted).SingleLine()
			})
			ui.Text(c, transferStatusText(task)).FontSize(9).TextColor(transferStatusColor(c, task.Status))
			switch task.Status {
			case transferRunning:
				if transferCanPause(task) && iconButtonSmall(c, iconPause, L("暂停")).Clicked() {
					d.pauseTransfer(task)
				}
				if iconButtonSmall(c, iconStop, L("取消")).Clicked() {
					d.cancelTransfer(task)
				}
			case transferPaused:
				if iconButtonSmall(c, iconPlay, L("继续")).Clicked() {
					d.resumeTransfer(task)
				}
				if iconButtonSmall(c, iconX, L("取消并删除临时文件")).Clicked() {
					d.cancelTransfer(task)
				}
			case transferFailed, transferCancelled:
				if iconButtonSmall(c, iconRefresh, L("重试")).Clicked() {
					d.retryTransfer(task)
				}
				if iconButtonSmall(c, iconX, L("移除记录")).Clicked() {
					d.removeTransfer(task)
				}
			case transferQueued:
				if iconButtonSmall(c, iconX, L("取消")).Clicked() {
					d.cancelTransfer(task)
				}
			case transferDone:
				if iconButtonSmall(c, iconX, L("移除记录")).Clicked() {
					d.removeTransfer(task)
				}
			}
		})
		if task.Total > 0 {
			value := float64(task.Done) / float64(task.Total)
			if value > 1 {
				value = 1
			}
			ui.Progress(c, value)
		} else if transferActiveStatus(task.Status) || task.Status == transferPaused || task.Done > 0 {
			ui.Progress(c, -1)
		}
		if label := transferProgressLabel(task); label != "" {
			ui.Text(c, label).FontSize(9).TextColor(t.TextMuted).SingleLine()
		}
		if task.Status == transferFailed && task.Err != "" {
			ui.Text(c, task.Err).FontSize(9).TextColor(t.Danger).MaxLines(2)
		}
	})
	col.ContextMenu(func(m *ui.Menu) {
		switch task.Status {
		case transferRunning:
			if transferCanPause(task) && m.Item(L("暂停")).Chosen() {
				d.pauseTransfer(task)
			}
			if m.Item(L("取消传输")).Chosen() {
				d.cancelTransfer(task)
			}
		case transferPaused:
			if m.Item(L("继续传输")).Chosen() {
				d.resumeTransfer(task)
			}
			if m.Item(L("取消并删除临时文件")).Chosen() {
				d.cancelTransfer(task)
			}
		case transferFailed, transferCancelled:
			if m.Item(L("重试")).Chosen() {
				d.retryTransfer(task)
			}
			if m.Item(L("移除记录")).Chosen() {
				d.removeTransfer(task)
			}
		}
	})
}

func transferProgressLabel(task *transferTask) string {
	if task.Total > 0 {
		line := fmt.Sprintf("%s / %s", humanBytes(task.Done), humanBytes(task.Total))
		if task.Status == transferRunning || task.Status == transferPausing {
			if speed := transferSpeedLabel(task.SpeedBPS); speed != "" {
				line += " · " + speed
			}
			if eta := transferETALabel(task.Total-task.Done, task.SpeedBPS); eta != "" {
				line += " · " + eta
			}
		}
		if task.Current != "" {
			line += " · " + filepath.Base(task.Current)
		}
		return line
	}
	line := humanBytes(task.Done)
	if task.Done > 0 {
		line += " " + L("已处理")
	}
	if task.Current != "" {
		line += " · " + filepath.Base(task.Current)
	}
	return line
}

func (d *desk) removeTransfer(task *transferTask) {
	if transferActiveStatus(task.Status) {
		return
	}
	if task.Status == transferPaused || task.Status == transferFailed || task.Status == transferCancelled {
		d.discardTransferParts(task)
	}
	kept := d.transfers[:0]
	for _, t := range d.transfers {
		if t != task {
			kept = append(kept, t)
		}
	}
	d.transfers = kept
	d.refreshTransferActivity()
	d.saveTransferQueue()
}

func transferKindLabel(kind string) string {
	switch kind {
	case transferUpload:
		return L("上传")
	case transferDownload:
		return L("下载")
	case transferFolder:
		return L("打包下载")
	}
	return L("传输")
}

func transferStatusKey(status string) string {
	switch status {
	case transferRunning, transferPausing, transferCancelling:
		return "connecting"
	case transferPaused:
		return "stopping"
	case transferDone:
		return "connected"
	case transferFailed:
		return "error"
	}
	return ""
}

func transferStatusText(task *transferTask) string {
	switch task.Status {
	case transferQueued:
		return L("等待中")
	case transferRunning:
		return L("进行中")
	case transferPausing:
		return L("正在暂停")
	case transferPaused:
		return L("已暂停")
	case transferCancelling:
		return L("正在取消")
	case transferCancelled:
		return L("已取消")
	case transferDone:
		return L("完成")
	case transferFailed:
		return L("失败")
	}
	return task.Status
}

func transferStatusColor(c *ui.Context, status string) ui.Color {
	t := c.Theme()
	switch status {
	case transferRunning, transferPausing, transferCancelling:
		return t.Accent
	case transferPaused:
		return t.Warning
	case transferDone:
		return t.TextMuted
	case transferFailed:
		return t.Danger
	}
	return t.TextMuted
}
