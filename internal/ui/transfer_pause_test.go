package ui

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func transferStatusOf(d *desk, t *transferTask) (string, string, string) {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	return t.Status, t.TempLocal, t.Err
}

func TestFolderZIPPausesInPlaceAndResumes(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := startTestSSH(t, "pw")
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{Name: "zip-pause", Address: "127.0.0.1", Port: srv.port()})
	d.reloadHosts()
	pack := filepath.Join(srv.root, "pack")
	if err := os.MkdirAll(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 96<<20)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "large.bin"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	d.enqueueDownload(h, "pack", "pack", zipPath, true)
	task := d.transfers[0]
	status, _, _ := transferStatusOf(d, task)
	var tempLocal string
	t.Logf("enqueued tasks=%d status=%s kind=%s local=%s", len(d.transfers), status, task.Kind, task.LocalPath)
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, _, _ = transferStatusOf(d, task)
		if status == transferRunning || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if status != transferRunning {
		t.Fatalf("transfer did not start: %s", status)
	}
	d.update(func() { d.pauseTransfer(task) })
	for {
		status, tempLocal, _ = transferStatusOf(d, task)
		if status == transferPaused || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status != transferPaused {
		t.Fatalf("transfer did not pause: %s", status)
	}
	if tempLocal == "" {
		t.Fatal("paused ZIP lost its temporary file")
	}
	d.update(func() { d.resumeTransfer(task) })
	var errText string
	for {
		status, _, errText = transferStatusOf(d, task)
		if status == transferDone || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status != transferDone {
		t.Fatalf("transfer did not finish: %s (%s)", status, errText)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var found bool
	for _, f := range zr.File {
		if f.Name == "pack/large.bin" {
			found = true
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if _, err := buf.ReadFrom(rc); err != nil {
				rc.Close()
				t.Fatal(err)
			}
			rc.Close()
			if !bytes.Equal(buf.Bytes(), payload) {
				t.Fatal("resumed ZIP entry differs from source")
			}
		}
	}
	if !found {
		t.Fatal("ZIP is missing pack/large.bin")
	}
}
