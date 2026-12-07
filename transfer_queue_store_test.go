package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTransferQueueRestoresInterruptedRowsAsRetryable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transfer-queue.json")
	started := time.Now().Add(-time.Hour)
	src := &desk{transferQueuePath: path, transferSeq: 9}
	src.transfers = []*transferTask{
		{
			ID: 7, Kind: transferUpload, HostID: "h1", Protocol: "sftp",
			HostName: "web", Title: "site", RemoteDir: "/srv", Paths: []string{"index.html"},
			Status: transferRunning, Started: started, Total: 100, Done: 40,
			TempRemote: "/srv/.fletra-part-7-index.html",
			State:      &transferState{Generation: 2, Completed: map[string]bool{"a": true}, UploadSigs: map[string]string{"a": "1:2"}},
		},
		{
			ID: 8, Kind: transferDownload, HostID: "h1", Protocol: "sftp",
			Title: "logs", LocalPath: "/tmp/logs", Status: transferPaused,
			State: &transferState{Generation: 1, DownloadOffset: 12, DownloadSig: "x"},
		},
		{
			ID: 3, Kind: transferDownload, HostID: "h1", Title: "old", Status: transferDone,
		},
		{
			ID: 4, Kind: transferDownload, HostID: "h1", Title: "gone", Status: transferCancelled,
		},
		{
			ID: 9, Kind: transferUpload, HostID: "h1", Title: "failed", Status: transferFailed, Err: "boom",
		},
	}
	src.saveTransferQueue()

	dst := &desk{transferQueuePath: path}
	dst.restoreTransferQueue()
	if len(dst.transfers) != 3 {
		t.Fatalf("restored %d tasks, want 3", len(dst.transfers))
	}
	if dst.transferSeq != 9 {
		t.Fatalf("sequence = %d, want 9", dst.transferSeq)
	}
	run := dst.transfers[0]
	if run.Status != transferFailed || run.Err == "" {
		t.Fatalf("interrupted task = %q err=%q, want failed with explanation", run.Status, run.Err)
	}
	if run.State == nil || !run.State.Completed["a"] || run.State.UploadSigs["a"] != "1:2" || run.State.Generation != 2 {
		t.Fatalf("resume state lost: %+v", run.State)
	}
	if run.TempRemote != "/srv/.fletra-part-7-index.html" || run.Done != 40 {
		t.Fatalf("task metadata lost: %+v", run)
	}
	paused := dst.transfers[1]
	if paused.Status != transferPaused || paused.Err == "" || paused.State.DownloadOffset != 12 {
		t.Fatalf("paused task not restored: %+v", paused)
	}
	if paused.Control != nil {
		t.Fatal("restored paused task must not carry a live control")
	}
	if failed := dst.transfers[2]; failed.Status != transferFailed || failed.Err != "boom" || failed.ID != 9 {
		t.Fatalf("failed task not restored: %+v", failed)
	}
}

func TestTransferQueueSaveSkipsFinishedRowsAndSurvivesCorruption(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transfer-queue.json")
	d := &desk{transferQueuePath: path, transferSeq: 2}
	d.transfers = []*transferTask{
		{ID: 1, Status: transferDone},
		{ID: 2, Status: transferCancelled},
	}
	d.saveTransferQueue()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || contains(string(b), "\"id\": 1") {
		t.Fatalf("finished rows should not be persisted: %s", b)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := &desk{transferQueuePath: path}
	dst.restoreTransferQueue()
	if len(dst.transfers) != 0 {
		t.Fatalf("corrupt queue restored %d tasks", len(dst.transfers))
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
