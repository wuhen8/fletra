package main

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

// transferQueueFile keeps only the description of unfinished transfers. It is
// written on queue changes, never from the transfer worker: progress ticks are
// frequent and a partial progress update is not worth an fsync. Bytes on disk
// are recovered from the managed partial files, so a stale Done value cannot
// corrupt a resumed file.
const transferQueueVersion = 1

type transferQueueDisk struct {
	Version int                `json:"version"`
	NextID  int                `json:"nextId"`
	Tasks   []transferDiskTask `json:"tasks"`
}

type transferDiskTask struct {
	ID         int       `json:"id"`
	Kind       string    `json:"kind"`
	HostID     string    `json:"hostId"`
	Protocol   string    `json:"protocol"`
	Session    string    `json:"session"`
	ConnKey    string    `json:"connKey"`
	HostName   string    `json:"hostName"`
	Title      string    `json:"title"`
	RemoteDir  string    `json:"remoteDir"`
	LocalPath  string    `json:"localPath"`
	Paths      []string  `json:"paths"`
	Status     string    `json:"status"`
	Err        string    `json:"err"`
	Started    time.Time `json:"started"`
	DoneAt     time.Time `json:"doneAt"`
	Total      int64     `json:"total"`
	Done       int64     `json:"done"`
	Current    string    `json:"current"`
	TempRemote string    `json:"tempRemote"`
	TempLocal  string    `json:"tempLocal"`

	State transferDiskState `json:"state"`
}

type transferDiskState struct {
	Generation     int               `json:"generation"`
	Completed      map[string]bool   `json:"completed"`
	UploadSigs     map[string]string `json:"uploadSigs"`
	DownloadOffset int64             `json:"downloadOffset"`
	DownloadSig    string            `json:"downloadSig"`
}

func transferDiskTaskFrom(t *transferTask) transferDiskTask {
	out := transferDiskTask{
		ID: t.ID, Kind: t.Kind, HostID: t.HostID, Protocol: t.Protocol,
		Session: t.Session, ConnKey: t.ConnKey, HostName: t.HostName,
		Title: t.Title, RemoteDir: t.RemoteDir, LocalPath: t.LocalPath,
		Paths: append([]string(nil), t.Paths...), Status: t.Status, Err: t.Err,
		Started: t.Started, DoneAt: t.DoneAt, Total: t.Total, Done: t.Done,
		Current: t.Current, TempRemote: t.TempRemote, TempLocal: t.TempLocal,
	}
	if t.State != nil {
		out.State = transferDiskState{
			Generation:     t.State.Generation,
			Completed:      cloneBoolMap(t.State.Completed),
			UploadSigs:     cloneStringMap(t.State.UploadSigs),
			DownloadOffset: t.State.DownloadOffset,
			DownloadSig:    t.State.DownloadSig,
		}
	}
	return out
}

func (t transferDiskTask) task() *transferTask {
	out := &transferTask{
		ID: t.ID, Kind: t.Kind, HostID: t.HostID, Protocol: t.Protocol,
		Session: t.Session, ConnKey: t.ConnKey, HostName: t.HostName,
		Title: t.Title, RemoteDir: t.RemoteDir, LocalPath: t.LocalPath,
		Paths: append([]string(nil), t.Paths...), Status: t.Status, Err: t.Err,
		Started: t.Started, DoneAt: t.DoneAt, Total: t.Total, Done: t.Done,
		Current: t.Current, TempRemote: t.TempRemote, TempLocal: t.TempLocal,
	}
	gen := t.State.Generation
	if gen < 1 {
		gen = 1
	}
	out.State = &transferState{
		Generation:     gen,
		Completed:      cloneBoolMap(t.State.Completed),
		UploadSigs:     cloneStringMap(t.State.UploadSigs),
		DownloadOffset: t.State.DownloadOffset,
		DownloadSig:    t.State.DownloadSig,
	}
	if out.State.Completed == nil {
		out.State.Completed = map[string]bool{}
	}
	if out.State.UploadSigs == nil {
		out.State.UploadSigs = map[string]string{}
	}
	return out
}

func cloneBoolMap(in map[string]bool) map[string]bool {
	if len(in) == 0 {
		return map[string]bool{}
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (d *desk) saveTransferQueue() {
	if d == nil || d.transferQueuePath == "" {
		return
	}
	disk := transferQueueDisk{Version: transferQueueVersion, NextID: d.transferSeq}
	for _, t := range d.transfers {
		if t == nil {
			continue
		}
		switch t.Status {
		case transferDone, transferCancelled:
			// Finished rows are transient UI history, not a resumable queue.
			continue
		}
		disk.Tasks = append(disk.Tasks, transferDiskTaskFrom(t))
	}
	b, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return
	}
	_ = writeFileAtomic(d.transferQueuePath, append(b, '\n'), 0o600)
}

func (d *desk) restoreTransferQueue() {
	if d == nil || d.transferQueuePath == "" {
		return
	}
	b, err := os.ReadFile(d.transferQueuePath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			d.notice = L("读取上次传输队列失败，已忽略。")
			d.noticeErr = true
		}
		return
	}
	var disk transferQueueDisk
	if err := json.Unmarshal(b, &disk); err != nil || disk.Version != transferQueueVersion {
		return
	}
	for _, saved := range disk.Tasks {
		t := saved.task()
		switch t.Status {
		case transferQueued, transferRunning, transferPausing, transferCancelling:
			// Never reconnect automatically on startup: credentials, host
			// reachability and the user's intent are not known yet.
			t.Status = transferFailed
			t.Err = L("应用已重启，传输已中断；点重试从断点继续。")
			t.DoneAt = time.Now()
			t.Control = nil
		case transferPaused:
			t.Control = nil
			if t.Kind == transferFolder {
				t.Err = L("应用已重启，点继续重新打包下载。")
			} else {
				t.Err = L("应用已重启，点继续从断点恢复。")
			}
		case transferFailed:
			t.Control = nil
		default:
			continue
		}
		d.transfers = append(d.transfers, t)
		if t.ID > d.transferSeq {
			d.transferSeq = t.ID
		}
	}
	if disk.NextID > d.transferSeq {
		d.transferSeq = disk.NextID
	}
	d.refreshTransferActivity()
}
