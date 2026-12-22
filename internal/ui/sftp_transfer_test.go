package ui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func transferTestSetup(t *testing.T) (*App, string, *testSSH) {
	t.Helper()
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "queue", Address: "127.0.0.1", Port: srv.port()})
	if res := app.Hub.Connect(context.Background(), host.ID); !res.Ok {
		t.Fatalf("connect: %s", res.Error)
	}
	t.Cleanup(func() { app.Close() })
	return app, host.ID, srv
}

func TestQueuedUploadPausesAndResumes(t *testing.T) {
	app, hostID, srv := transferTestSetup(t)
	localDir := t.TempDir()
	local := filepath.Join(localDir, "large.bin")
	payload := bytes.Repeat([]byte("0123456789abcdef"), 256*1024) // 4 MiB
	if err := os.WriteFile(local, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	files := NewFilesAt(app, "")
	state := newTransferState()
	var pauseAt int64 = 900 * 1024
	paused := false
	cb := transferCallbacks{
		Progress: func(done, total int64, current string) {
			if !paused && done > pauseAt {
				paused = true
			}
		},
		Check: func() error {
			if paused {
				return errTransferPaused
			}
			return nil
		},
	}
	report, err := files.UploadPathsManaged(context.Background(), hostID, "upload", []string{local}, 7, state, cb)
	if err == nil || !isTransferError(err, errTransferPaused) {
		t.Fatalf("first upload err = %v, report=%+v", err, report)
	}
	part := filepath.Join("upload", fmt.Sprintf(".large.bin.fletra-part-7-%d", state.CurrentGeneration()))
	if state.CurrentGeneration() != 1 {
		t.Fatalf("generation = %d", state.CurrentGeneration())
	}
	// The remote part is relative to the SFTP home; the test server root is
	// the home itself.
	partPath := filepath.Join(srv.root, part)
	info, statErr := os.Stat(partPath)
	if statErr != nil {
		t.Fatalf("partial file missing: %v", statErr)
	}
	if info.Size() == 0 || info.Size() >= int64(len(payload)) {
		t.Fatalf("partial size = %d", info.Size())
	}
	if _, err := os.Stat(filepath.Join(srv.root, "upload", "large.bin")); !os.IsNotExist(err) {
		t.Fatal("final file appeared before the upload completed")
	}

	// Resume with the same task ID and state; no pause this time.
	paused = false
	report, err = files.UploadPathsManaged(context.Background(), hostID, "upload", []string{local}, 7, state, transferCallbacks{})
	if err != nil {
		t.Fatalf("resume upload: %v (%+v)", err, report)
	}
	got, err := os.ReadFile(filepath.Join(srv.root, "upload", "large.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("uploaded content differs: got %d bytes, want %d", len(got), len(payload))
	}
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatal("partial file remained after completion")
	}
}

func TestQueuedDownloadPausesAndResumes(t *testing.T) {
	app, hostID, srv := transferTestSetup(t)
	payload := bytes.Repeat([]byte("abcdefghijklmnop"), 256*1024)
	remote := filepath.Join("download", "large.bin")
	if err := os.MkdirAll(filepath.Join(srv.root, "download"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.root, remote), payload, 0o640); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(t.TempDir(), "large.bin")
	files := NewFilesAt(app, "")
	state := newTransferState()
	paused := false
	cb := transferCallbacks{
		Progress: func(done, total int64, current string) {
			if !paused && done > 900*1024 {
				paused = true
			}
		},
		Check: func() error {
			if paused {
				return errTransferPaused
			}
			return nil
		},
	}
	err := files.DownloadFileManaged(context.Background(), hostID, remote, local, 9, state, cb)
	if err == nil || !isTransferError(err, errTransferPaused) {
		t.Fatalf("first download err = %v", err)
	}
	part := local + fmt.Sprintf(".fletra-part-9-%d", state.CurrentGeneration())
	info, statErr := os.Stat(part)
	if statErr != nil {
		t.Fatalf("local partial missing: %v", statErr)
	}
	if info.Size() == 0 || info.Size() >= int64(len(payload)) {
		t.Fatalf("partial size = %d", info.Size())
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Fatal("final local file appeared before download completed")
	}

	paused = false
	if err := files.DownloadFileManaged(context.Background(), hostID, remote, local, 9, state, transferCallbacks{}); err != nil {
		t.Fatalf("resume download: %v", err)
	}
	got, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded content differs: got %d bytes, want %d", len(got), len(payload))
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("local partial remained after completion")
	}
}

func isTransferError(err error, want error) bool {
	for err != nil {
		if err == want {
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}

func TestUploadConflictsDetectsExistingTargets(t *testing.T) {
	app, hostID, srv := transferTestSetup(t)
	localDir := t.TempDir()
	local := filepath.Join(localDir, "existing.txt")
	if err := os.WriteFile(local, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srv.root, "upload"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srv.root, "upload", "existing.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := NewFilesAt(app, "")
	conflicts, err := files.UploadConflicts(context.Background(), hostID, "upload", []string{local})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].Name != "existing.txt" || conflicts[0].IsDir {
		t.Fatalf("conflicts = %+v", conflicts)
	}

	missing := filepath.Join(localDir, "missing.txt")
	if err := os.WriteFile(missing, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	conflicts, err = files.UploadConflicts(context.Background(), hostID, "upload", []string{missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("missing target reported as conflict: %+v", conflicts)
	}

	localFolder := filepath.Join(localDir, "folder")
	if err := os.MkdirAll(filepath.Join(localFolder, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localFolder, "nested", "keep.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srv.root, "upload", "folder", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A directory that only exists remotely is merged, not reported.
	conflicts, err = files.UploadConflicts(context.Background(), hostID, "upload", []string{localFolder})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("safe folder merge reported as conflict: %+v", conflicts)
	}
	if err := os.WriteFile(filepath.Join(srv.root, "upload", "folder", "nested", "keep.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	conflicts, err = files.UploadConflicts(context.Background(), hostID, "upload", []string{localFolder})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].IsDir || conflicts[0].Name != "folder/nested/keep.txt" {
		t.Fatalf("nested folder conflict = %+v", conflicts)
	}
}

func TestFolderZIPPauseIsLimitedToSFTP(t *testing.T) {
	folder := &transferTask{Kind: transferFolder, Protocol: ProtocolSSH}
	if !transferCanPause(folder) {
		t.Fatal("SFTP folder ZIP should pause in place")
	}
	ftpFolder := &transferTask{Kind: transferFolder, Protocol: ProtocolFTP}
	if transferCanPause(ftpFolder) {
		t.Fatal("FTP folder ZIP cannot keep a data connection through pause")
	}
	file := &transferTask{Kind: transferDownload, Protocol: ProtocolSSH}
	if !transferCanPause(file) {
		t.Fatal("single file transfer lost pause")
	}
	ftpFile := &transferTask{Kind: transferDownload, Protocol: ProtocolFTP}
	if transferCanPause(ftpFile) {
		t.Fatal("FTP file transfer offered pause")
	}
}

func TestBatchUploadStopsOnExistingTargetWithoutOverwrite(t *testing.T) {
	app, hostID, srv := transferTestSetup(t)
	local := filepath.Join(t.TempDir(), "batch.txt")
	if err := os.WriteFile(local, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	remoteDir := filepath.Join(srv.root, "batch-overwrite")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(remoteDir, "batch.txt")
	if err := os.WriteFile(remote, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	var events []UploadEvent
	err := NewBatch(app).UploadAllWithOverwrite(context.Background(), []string{hostID}, "batch-overwrite", []string{local}, false, func(ev UploadEvent) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sawError, sawDone := false, false
	for _, ev := range events {
		if ev.Kind == "error" {
			sawError = true
		}
		if ev.Kind == "done" {
			sawDone = true
		}
	}
	if !sawError || sawDone {
		t.Fatalf("events without overwrite = %+v", events)
	}
	if got, err := os.ReadFile(remote); err != nil || string(got) != "old" {
		t.Fatalf("remote changed without overwrite: %q, %v", got, err)
	}

	events = nil
	err = NewBatch(app).UploadAllWithOverwrite(context.Background(), []string{hostID}, "batch-overwrite", []string{local}, true, func(ev UploadEvent) error {
		events = append(events, ev)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sawDone = false
	for _, ev := range events {
		if ev.Kind == "done" {
			sawDone = true
		}
	}
	if !sawDone {
		t.Fatalf("events with overwrite = %+v", events)
	}
	if got, err := os.ReadFile(remote); err != nil || string(got) != "new" {
		t.Fatalf("remote not overwritten: %q, %v", got, err)
	}
}

// A paused upload leaves a remote partial. If the source file changes before
// the retry, the partial belongs to the old content and must not be extended.
func TestQueuedUploadDiscardsStalePartial(t *testing.T) {
	app, hostID, srv := transferTestSetup(t)
	local := filepath.Join(t.TempDir(), "changed.bin")
	payload := bytes.Repeat([]byte("old-content-"), 128*1024)
	if err := os.WriteFile(local, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	files := NewFilesAt(app, "")
	state := newTransferState()
	paused := false
	cb := transferCallbacks{
		Progress: func(done, total int64, current string) {
			if done > 256*1024 {
				paused = true
			}
		},
		Check: func() error {
			if paused {
				return errTransferPaused
			}
			return nil
		},
	}
	if _, err := files.UploadPathsManaged(context.Background(), hostID, "stale", []string{local}, 11, state, cb); !isTransferError(err, errTransferPaused) {
		t.Fatalf("first upload err = %v", err)
	}
	// Same size, different bytes, newer mtime.
	changed := bytes.Repeat([]byte("new-content!"), 128*1024)
	if err := os.WriteFile(local, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(local, future, future); err != nil {
		t.Fatal(err)
	}
	report, err := files.UploadPathsManaged(context.Background(), hostID, "stale", []string{local}, 11, state, transferCallbacks{})
	if err != nil {
		t.Fatalf("retry upload: %v (%+v)", err, report)
	}
	got, err := os.ReadFile(filepath.Join(srv.root, "stale", "changed.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, changed) {
		t.Fatalf("stale partial was resumed: uploaded content mixes old and new bytes")
	}
}
