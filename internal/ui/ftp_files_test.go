package ui

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	filedriver "github.com/goftp/file-driver"
	goftp "github.com/goftp/server"
	"github.com/wuhen8/fletra/internal/store"
)

func startTestFTPServer(t *testing.T, root string) (host string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	srv := goftp.NewServer(&goftp.ServerOpts{
		Factory: &filedriver.FileDriverFactory{
			RootPath: root,
			Perm:     goftp.NewSimplePerm("test", "test"),
		},
		Auth:     &goftp.SimpleAuth{Name: "tester", Password: "secret"},
		Hostname: "127.0.0.1",
		Port:     port,
		PublicIp: "127.0.0.1",
		Logger:   &goftp.DiscardLogger{},
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Shutdown()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	})
	// The listener is already accepting; give Serve a moment to install its
	// shutdown hooks before the first client arrives.
	time.Sleep(30 * time.Millisecond)
	return "127.0.0.1", port
}

func saveTestFTPHost(t *testing.T, d *desk, host string, port int) HostSummary {
	t.Helper()
	return saveTestHost(t, d, HostInput{
		Name:            "ftp-test",
		Protocol:        ProtocolFTP,
		Address:         host,
		Port:            port,
		Username:        "tester",
		Password:        "secret",
		PasswordChanged: true,
	})
}

func TestFTPHostSaveAndSummary(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	host := saveTestHost(t, d, HostInput{
		Name:            "files",
		Protocol:        ProtocolFTP,
		Address:         "ftp.example.com",
		Port:            21,
		Username:        "deploy",
		Password:        "s3cret",
		PasswordChanged: true,
	})
	if host.Protocol != ProtocolFTP || host.Port != 21 || host.Username != "deploy" || host.StoredUsername != "deploy" {
		t.Fatalf("FTP summary = %+v", host)
	}
	if !host.HasPassword || host.PasswordSource != "host" {
		t.Fatalf("FTP password summary = %+v", host)
	}
	hc, err := d.app.Store.Host(host.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hc.Username != "deploy" || hc.AuthMode != AuthAuto || hc.ProxyJump != "" {
		t.Fatalf("stored FTP host = %+v", hc)
	}
	if got := d.app.Store.Vault().Get(store.HostPasswordKey(host.ID)); got != "s3cret" {
		t.Fatalf("vault password = %q", got)
	}
	if hostdisplay.Addr(host) != "ftp.example.com" || hostdisplay.ProtocolLine(host) != "FTP · deploy@ftp.example.com" {
		t.Fatalf("FTP display = %q / %q", hostdisplay.Addr(host), hostdisplay.ProtocolLine(host))
	}
}

func TestFTPFileServiceBrowseEditTransferAndDelete(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello ftp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "nested.txt"), []byte("nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostAddrValue, port := startTestFTPServer(t, root)
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveTestFTPHost(t, d, hostAddrValue, port)
	files := NewFilesAt(d.app, "")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	dir, err := files.ListAt(ctx, h.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if dir.Path != "/" || len(dir.Entries) < 2 {
		t.Fatalf("root listing = %+v", dir)
	}
	foundHello, foundDocs := false, false
	for _, e := range dir.Entries {
		foundHello = foundHello || (e.Name == "hello.txt" && !e.IsDir)
		foundDocs = foundDocs || (e.Name == "docs" && e.IsDir)
	}
	if !foundHello || !foundDocs {
		t.Fatalf("missing entries: %+v", dir.Entries)
	}
	sub, err := files.ListAt(ctx, h.ID, "docs", "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.Entries) != 1 || sub.Entries[0].Name != "nested.txt" {
		t.Fatalf("sub listing = %+v", sub)
	}

	doc, err := files.ReadText(ctx, h.ID, "hello.txt")
	if err != nil || doc.Text != "hello ftp\n" {
		t.Fatalf("ReadText = %+v, %v", doc, err)
	}
	if err := saveTestText(files, ctx, h.ID, "hello.txt", "updated\n"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "hello.txt")); string(data) != "updated\n" {
		t.Fatalf("saved bytes = %q", string(data))
	}

	if err := files.CreateFile(ctx, h.ID, "created.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "created.txt")); err != nil {
		t.Fatalf("created file missing: %v", err)
	}
	if err := files.Mkdir(ctx, h.ID, "newdir"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "newdir")); err != nil {
		t.Fatalf("created dir missing: %v", err)
	}
	if err := files.Rename(ctx, h.ID, "created.txt", "renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}

	uploadLocal := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(uploadLocal, []byte("uploaded\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := uploadTestPaths(files, ctx, h.ID, "docs", []string{uploadLocal})
	if err != nil || len(report.Uploaded) != 1 {
		t.Fatalf("UploadPaths = %+v, %v", report, err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "docs", "upload.txt")); string(data) != "uploaded\n" {
		t.Fatalf("uploaded bytes = %q", string(data))
	}

	downloadLocal := filepath.Join(t.TempDir(), "downloaded.txt")
	if err := downloadTestFile(files, ctx, h.ID, "docs/upload.txt", downloadLocal); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(downloadLocal); string(data) != "uploaded\n" {
		t.Fatalf("downloaded bytes = %q", string(data))
	}

	zipPath := filepath.Join(t.TempDir(), "docs.zip")
	if err := downloadTestFolder(files, ctx, h.ID, "docs", zipPath); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Name == "docs/nested.txt" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(rc)
			rc.Close()
			if string(data) != "nested\n" {
				t.Fatalf("zip nested bytes = %q", string(data))
			}
		}
	}
	if !strings.Contains(strings.Join(names, ","), "docs/nested.txt") {
		t.Fatalf("zip names = %v", names)
	}

	if err := files.Remove(ctx, h.ID, "renamed.txt", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "renamed.txt")); !os.IsNotExist(err) {
		t.Fatalf("renamed file still exists: %v", err)
	}
	if err := files.Remove(ctx, h.ID, "newdir", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "newdir")); !os.IsNotExist(err) {
		t.Fatalf("newdir still exists: %v", err)
	}
}

func TestChangingProtocolClearsOldHostPassword(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ssh := saveTestHost(t, d, HostInput{
		Name: "old-ssh", Protocol: ProtocolSSH, Address: "10.0.0.8", Port: 22,
		Username: "deploy", Password: "ssh-secret", PasswordChanged: true, AuthMode: AuthPassword,
	})
	if !ssh.HasPassword {
		t.Fatal("SSH password was not saved")
	}
	ftp := saveTestHost(t, d, HostInput{
		ID: ssh.ID, Name: ssh.Name, Protocol: ProtocolFTP, Address: ssh.Address, Port: 21,
		Username: "ftp-user", AuthMode: AuthAuto,
	})
	if ftp.HasPassword {
		t.Fatalf("FTP host kept the old SSH password: %+v", ftp)
	}
	if got := d.app.Store.Vault().Get(store.HostPasswordKey(ssh.ID)); got != "" {
		t.Fatalf("old SSH password still in vault: %q", got)
	}
}

func TestFTPWriteRevisionDetectsRemoteChange(t *testing.T) {
	root := t.TempDir()
	host, port := startTestFTPServer(t, root)
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveTestFTPHost(t, d, host, port)
	files := NewFilesAt(d.app, "")
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(root, "race.txt"), []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := files.ReadText(ctx, h.ID, "race.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "race.txt"), []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := saveTestTextRevision(files, ctx, h.ID, "race.txt", "mine\n", doc.Revision); !errors.Is(err, errRemoteChanged) {
		t.Fatalf("FTP save error = %v, want remote-changed", err)
	}
}
