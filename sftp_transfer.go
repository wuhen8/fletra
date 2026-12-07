package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"

	"github.com/wuhen8/fletra/internal/atomicfile"
)

var (
	errTransferPaused    = errors.New("transfer paused")
	errTransferCancelled = errors.New("transfer cancelled")
)

// transferState survives a pause, a failed connection or a retry within one
// app session. The queue deliberately does not restore transfers across app
// restarts: reconnecting needs credentials and a host that is still reachable,
// and a stale queue would otherwise look live after a reboot.
type transferState struct {
	Generation     int
	Completed      map[string]bool
	UploadSigs     map[string]string
	DownloadOffset int64
	DownloadSig    string
}

func newTransferState() *transferState {
	return &transferState{
		Generation: 1,
		Completed:  map[string]bool{},
		UploadSigs: map[string]string{},
	}
}

func (s *transferState) reset() {
	if s == nil {
		return
	}
	s.Generation++
	s.Completed = map[string]bool{}
	s.UploadSigs = map[string]string{}
	s.DownloadOffset = 0
	s.DownloadSig = ""
}

func (s *transferState) generation() int {
	if s == nil || s.Generation < 1 {
		return 1
	}
	return s.Generation
}

// transferCallbacks are the queue's observation points inside a transfer.
// Check is called between chunks and returns errTransferPaused or
// errTransferCancelled when the user takes control.
type transferCallbacks struct {
	Progress func(done, total int64, current string)
	Temp     func(remote, local string)
	Check    func() error
}

func (cb transferCallbacks) check() error {
	if cb.Check == nil {
		return nil
	}
	return cb.Check()
}

func (cb transferCallbacks) progress(done, total int64, current string) {
	if cb.Progress != nil {
		cb.Progress(done, total, current)
	}
}

func (cb transferCallbacks) temp(remote, local string) {
	if cb.Temp != nil {
		cb.Temp(remote, local)
	}
}

// openTransferClient returns a dedicated SFTP channel for one queued
// transfer. Local control-socket hosts share their single control connection;
// normal hosts get a fresh channel over the already authenticated SSH client.
func (f *Files) openTransferClient(ctx context.Context, hostID string) (client *sftp.Client, owned bool, err error) {
	if f.isFTPHost(hostID) {
		return nil, false, errors.New(L("该主机不是 SFTP 协议"))
	}
	if f.app.store.IsTempHost(hostID) {
		client, err = f.sftp(ctx, hostID)
		return client, false, err
	}
	key := f.connKey
	if key == "" {
		key = hostID
	}
	client, err = f.app.hub.SFTPStandaloneKey(ctx, hostID, key)
	if err != nil {
		return nil, false, err
	}
	return client, true, nil
}

func transferPartSuffix(taskID, generation int) string {
	return fmt.Sprintf(".fletra-part-%d-%d", taskID, generation)
}

func remoteTransferPart(target string, taskID, generation int) string {
	dir, name := path.Split(target)
	if name == "" || name == "." || name == ".." {
		name = "upload"
	}
	return path.Join(dir, "."+name+transferPartSuffix(taskID, generation))
}

func localTransferPart(local string, taskID, generation int) string {
	return local + transferPartSuffix(taskID, generation)
}

func uploadFileSignature(info os.FileInfo) string {
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

// UploadPathsManaged is the queued-upload path. It uploads each file to a
// deterministic partial file, resumes from that partial's size after a pause
// or a dropped connection, and renames it into place only after the complete
// file has been written. A source file whose size or mtime changed between
// attempts starts over instead of appending stale bytes.
func (f *Files) UploadPathsManaged(ctx context.Context, hostID, remoteDir string, localPaths []string, taskID int, state *transferState, cb transferCallbacks) (UploadReport, error) {
	if f.isFTPHost(hostID) {
		if err := cb.check(); err != nil {
			return UploadReport{}, err
		}
		return ftpUploadPaths(ctx, f, hostID, remoteDir, localPaths)
	}
	if len(localPaths) == 0 {
		return UploadReport{}, errors.New(L("没有要上传的文件"))
	}
	plan, err := buildUploadPlan(localPaths, remoteDir)
	if err != nil {
		return UploadReport{}, err
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return UploadReport{}, err
	}
	if owned {
		stopCancel := closeSFTPOnCancel(ctx, client)
		defer stopCancel()
		defer client.Close()
	}
	if state == nil {
		state = newTransferState()
	}
	if state.Completed == nil {
		state.Completed = map[string]bool{}
	}
	if state.UploadSigs == nil {
		state.UploadSigs = map[string]string{}
	}
	total := int64(0)
	for _, item := range plan {
		total += item.Size
	}
	done := int64(0)
	report := UploadReport{}
	for _, item := range plan {
		if err := cb.check(); err != nil {
			return report, err
		}
		info, statErr := os.Stat(item.Local)
		if statErr != nil {
			report.Failed = append(report.Failed, fmt.Sprintf("%s：%v", item.Local, statErr))
			continue
		}
		sig := uploadFileSignature(info)
		if old, ok := state.UploadSigs[item.Local]; ok && old != sig {
			state.Completed[item.Remote] = false
		}
		state.UploadSigs[item.Local] = sig
		if state.Completed[item.Remote] {
			done += item.Size
			cb.progress(done, total, item.Remote)
			continue
		}
		sent, copyErr := f.copyLocalToRemoteManaged(ctx, client, item, taskID, state.generation(), state, cb, done, total)
		if copyErr != nil {
			done += sent
			if errors.Is(copyErr, errTransferPaused) || errors.Is(copyErr, errTransferCancelled) {
				cb.progress(done, total, item.Remote)
				return report, copyErr
			}
			report.Failed = append(report.Failed, fmt.Sprintf("%s：%v", item.Local, copyErr))
			continue
		}
		done += item.Size
		state.Completed[item.Remote] = true
		cb.progress(done, total, item.Remote)
		report.Uploaded = append(report.Uploaded, item.Remote)
	}
	if len(report.Failed) > 0 {
		return report, fmt.Errorf(L("%d 个文件上传失败"), len(report.Failed))
	}
	return report, nil
}

func (f *Files) copyLocalToRemoteManaged(ctx context.Context, client *sftp.Client, item uploadItem, taskID, generation int, state *transferState, cb transferCallbacks, doneBase, total int64) (int64, error) {
	info, err := os.Stat(item.Local)
	if err != nil {
		return 0, fmt.Errorf(L("读取 %s 失败：%w"), item.Local, err)
	}
	if err := mkdirAll(client, path.Dir(item.Remote)); err != nil {
		return 0, err
	}
	target, err := atomicfile.ResolveRemoteWriteTarget(client, item.Remote)
	if err != nil {
		return 0, err
	}
	tmp := remoteTransferPart(target, taskID, generation)
	offset := int64(0)
	if part, statErr := client.Stat(tmp); statErr == nil && !part.IsDir() && part.Size() <= info.Size() {
		offset = part.Size()
	}
	if offset == 0 {
		_ = client.Remove(tmp)
	}
	dst, err := client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE)
	if err != nil {
		return 0, fmt.Errorf(L("创建远程临时文件 %s 失败：%w"), tmp, err)
	}
	cb.temp(tmp, "")
	cleanup := true
	defer func() {
		if cleanup {
			_ = dst.Close()
		}
	}()
	src, err := os.Open(item.Local)
	if err != nil {
		_ = client.Remove(tmp)
		return 0, fmt.Errorf(L("打开 %s 失败：%w"), item.Local, err)
	}
	defer src.Close()
	if offset > 0 {
		if _, err := dst.Seek(offset, io.SeekStart); err != nil {
			_ = client.Remove(tmp)
			return 0, fmt.Errorf(L("续传 %s 失败：%w"), item.Remote, err)
		}
		if _, err := src.Seek(offset, io.SeekStart); err != nil {
			_ = client.Remove(tmp)
			return 0, fmt.Errorf(L("续传 %s 失败：%w"), item.Remote, err)
		}
	}
	sent := offset
	buf := make([]byte, 256*1024)
	for {
		if err := cb.check(); err != nil {
			_ = dst.Close()
			if errors.Is(err, errTransferCancelled) {
				_ = client.Remove(tmp)
			}
			cb.progress(doneBase+sent, total, item.Remote)
			return sent, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				_ = dst.Close()
				return sent, fmt.Errorf(L("写入 %s 失败：%w"), item.Remote, writeErr)
			}
			sent += int64(n)
			cb.progress(doneBase+sent, total, item.Remote)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = dst.Close()
			return sent, readErr
		}
	}
	if err := dst.Close(); err != nil {
		return sent, err
	}
	if info.Mode().Perm() != 0 {
		_ = client.Chmod(tmp, info.Mode().Perm())
	}
	if err := atomicfile.RenameRemoteFile(client, tmp, target); err != nil {
		return sent, err
	}
	cleanup = false
	cb.temp("", "")
	return sent, nil
}

// DownloadFileManaged is the queued single-file download. It writes a local
// partial file and resumes from its size; the final name only appears after
// the remote file has been read completely.
func (f *Files) DownloadFileManaged(ctx context.Context, hostID, remotePath, localPath string, taskID int, state *transferState, cb transferCallbacks) error {
	if f.isFTPHost(hostID) {
		if err := cb.check(); err != nil {
			return err
		}
		client, err := f.openFTP(ctx, hostID)
		if err != nil {
			return err
		}
		defer client.Quit()
		return ftpDownloadTo(ctx, client, remotePath, localPath)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		stopCancel := closeSFTPOnCancel(ctx, client)
		defer stopCancel()
		defer client.Close()
	}
	src, err := client.Open(remotePath)
	if err != nil {
		return fmt.Errorf(L("打开远程文件失败：%w"), err)
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New(L("这是文件夹，不能直接下载为文件"))
	}
	if state == nil {
		state = newTransferState()
	}
	sig := uploadFileSignature(info)
	if state.DownloadSig != "" && state.DownloadSig != sig {
		state.DownloadOffset = 0
	}
	state.DownloadSig = sig
	total := info.Size()
	tmp := localTransferPart(localPath, taskID, state.generation())
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return fmt.Errorf(L("创建本地目录失败：%w"), err)
	}
	offset := state.DownloadOffset
	if part, statErr := os.Stat(tmp); statErr == nil && !part.IsDir() && part.Size() <= total {
		offset = part.Size()
	}
	if offset > 0 {
		if part, statErr := os.Stat(tmp); statErr != nil || part.Size() != offset {
			offset = 0
		}
	}
	if offset == 0 {
		_ = os.Remove(tmp)
	}
	dst, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf(L("创建本地临时文件失败：%w"), err)
	}
	cb.temp("", tmp)
	closed := false
	defer func() {
		if !closed {
			_ = dst.Close()
		}
	}()
	if offset > 0 {
		if _, err := dst.Seek(offset, io.SeekStart); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if _, err := src.Seek(offset, io.SeekStart); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	sent := offset
	buf := make([]byte, 256*1024)
	for {
		if err := cb.check(); err != nil {
			_ = dst.Close()
			if errors.Is(err, errTransferCancelled) {
				_ = os.Remove(tmp)
			}
			cb.progress(sent, total, remotePath)
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				_ = dst.Close()
				return fmt.Errorf(L("写入本地文件失败：%w"), writeErr)
			}
			sent += int64(n)
			cb.progress(sent, total, remotePath)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = dst.Close()
			return fmt.Errorf(L("读取远程文件失败：%w"), readErr)
		}
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return fmt.Errorf(L("写入本地文件失败：%w"), err)
	}
	if info.Mode().Perm() != 0 {
		_ = dst.Chmod(info.Mode().Perm())
	}
	if err := dst.Close(); err != nil {
		return fmt.Errorf(L("关闭本地文件失败：%w"), err)
	}
	closed = true
	if err := os.Rename(tmp, localPath); err != nil {
		return fmt.Errorf(L("替换本地文件 %s 失败：%w"), localPath, err)
	}
	cb.temp("", "")
	return nil
}

// DownloadFolderManaged streams a remote folder into a local ZIP. A ZIP
// cannot be resumed safely because its central directory is written last, so
// pause keeps the task and a retry starts a fresh archive. Progress is
// reported in processed bytes; the total is unknown until the walk finishes.
func (f *Files) DownloadFolderManaged(ctx context.Context, hostID, remotePath, localZip string, cb transferCallbacks) error {
	if f.isFTPHost(hostID) {
		if err := cb.check(); err != nil {
			return err
		}
		return ftpDownloadFolder(ctx, f, hostID, remotePath, localZip)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		stopCancel := closeSFTPOnCancel(ctx, client)
		defer stopCancel()
		defer client.Close()
	}
	info, err := client.Stat(remotePath)
	if err != nil {
		return fmt.Errorf(L("文件夹不存在：%s"), remotePath)
	}
	if !info.IsDir() {
		return errors.New(L("这不是文件夹"))
	}
	root := strings.TrimSuffix(strings.TrimSpace(remotePath), "/")
	if root == "" {
		root = "/"
	}
	name := path.Base(root)
	if name == "." || name == "/" || name == "" {
		name = "download"
	}
	cb.progress(0, 0, name)
	return atomicfile.WriteLocalNotify(localZip, 0o644, func(tmp string) { cb.temp("", tmp) }, func(dst *os.File) error {
		zw := zip.NewWriter(dst)
		rootHdr := &zip.FileHeader{Name: name + "/", Method: zip.Store}
		rootHdr.SetMode(info.Mode())
		rootHdr.SetModTime(info.ModTime())
		if _, err := zw.CreateHeader(rootHdr); err != nil {
			_ = zw.Close()
			return fmt.Errorf(L("写入 ZIP 目录失败：%w"), err)
		}
		var processed atomicInt64
		zipErr := zipRemoteFolder(ctx, client, zw, root, name, func(rel string, n int64) {
			processed.add(n)
			cb.progress(processed.load(), 0, rel)
		}, cb.check)
		closeErr := zw.Close()
		if zipErr != nil {
			return zipErr
		}
		if closeErr != nil {
			return fmt.Errorf(L("写入 ZIP 失败：%w"), closeErr)
		}
		return nil
	})
}

// atomicInt64 avoids pulling sync/atomic into the main transfer code just for
// one counter that is written from a single goroutine.
type atomicInt64 struct{ v int64 }

func (a *atomicInt64) add(n int64) { a.v += n }
func (a *atomicInt64) load() int64 { return a.v }

// RemoveTransferParts deletes a paused or cancelled transfer's partial files.
// It is best effort: a host that is already gone simply leaves the temp file
// behind rather than turning cleanup into a second failure.
func (f *Files) RemoveTransferParts(ctx context.Context, hostID string, remoteParts []string, localParts []string) {
	for _, p := range localParts {
		if p != "" {
			_ = os.Remove(p)
		}
	}
	for _, p := range remoteParts {
		if p == "" {
			continue
		}
		client, owned, err := f.openTransferClient(ctx, hostID)
		if err != nil {
			return
		}
		if owned {
			defer client.Close()
		}
		_ = client.Remove(p)
	}
}

// transferSpeedLabel is shared by the queue row and tests.
func transferSpeedLabel(bytesPerSecond int64) string {
	if bytesPerSecond <= 0 {
		return ""
	}
	return humanBytes(bytesPerSecond) + "/s"
}

func transferETALabel(remaining int64, bytesPerSecond int64) string {
	if bytesPerSecond <= 0 || remaining <= 0 {
		return ""
	}
	sec := float64(remaining) / float64(bytesPerSecond)
	if sec < 1 {
		return L("即将完成")
	}
	if sec < 60 {
		return fmt.Sprintf(L("约 %d 秒"), int(sec+0.5))
	}
	if sec < 3600 {
		return fmt.Sprintf(L("约 %d 分钟"), int(sec/60+0.5))
	}
	return fmt.Sprintf(L("约 %.1f 小时"), sec/3600)
}

func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	for _, unit := range units {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
	}
	return fmt.Sprintf("%.1f PB", v/1024)
}

// transferDurationText keeps the start/finish line compact.
func transferDurationText(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
