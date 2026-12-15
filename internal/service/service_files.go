package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/pkg/sftp"

	"github.com/wuhen8/fletra/internal/atomicfile"
	"github.com/wuhen8/fletra/internal/textenc"
)

// validRemoteEntryName rejects names that can escape a directory when a
// remote server returns something other than a basename. SFTP servers
// normally return basenames, but a malicious or broken server must not be
// able to make Fletra delete or package files outside the selected directory.
func validRemoteEntryName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// safeRemoteArchiveName turns a remote directory basename into a ZIP root
// entry. The root itself is also untrusted: a path ending in ".." must not
// become a traversal entry in the archive.
func safeRemoteArchiveName(name string) string {
	name = strings.TrimSpace(name)
	if !validRemoteEntryName(name) || name == "/" {
		return "download"
	}
	return name
}

// Files is the service for browsing and transferring files over SFTP.
type Files struct {
	app     *App
	connKey string
}

func (f *Files) sftp(ctx context.Context, hostID string) (*sftp.Client, error) {
	if f.connKey == "" {
		return f.app.Hub.SFTP(ctx, hostID)
	}
	return f.app.Hub.SFTPKey(ctx, hostID, f.connKey)
}

func (f *Files) ensure(ctx context.Context, hostID string) (*Connection, error) {
	if f.connKey == "" {
		return f.app.Hub.Ensure(ctx, hostID)
	}
	return f.app.Hub.EnsureKey(ctx, hostID, f.connKey, nil)
}

// List returns a remote directory's entries. An empty path lists the home
// directory.
func (f *Files) List(ctx context.Context, hostID, dir string) (Directory, error) {
	return f.ListAt(ctx, hostID, dir, "")
}

// ListAt lists a directory with an optional known home path. The UI passes
// the home it already has so opening a folder costs only OPENDIR/READDIR,
// without two extra RealPath round trips. Absolute clean paths are passed
// straight to ReadDir; relative paths and ~ still resolve through RealPath.
func (f *Files) ListAt(ctx context.Context, hostID, dir, knownHome string) (Directory, error) {
	if f.isFTPHost(hostID) {
		return ftpList(ctx, f, hostID, dir, knownHome)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return Directory{}, err
	}
	if owned {
		defer client.Close()
	}
	// RealPath has no context variant, so a server that stops answering
	// would block this call forever. Cancelling closes only this dedicated
	// channel; the file browser's cached channel and any editor stay intact.
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	home := knownHome
	if home == "" {
		home, err = client.RealPath(".")
		if err != nil {
			home = "/"
		}
	}
	if dir == "" {
		dir = home
	}
	dir = expandRemoteHome(dir, home)
	real := dir
	if !path.IsAbs(real) || path.Clean(real) != real {
		real, err = client.RealPath(dir)
		if err != nil {
			return Directory{}, fmt.Errorf(L("目录不存在：%s"), dir)
		}
	}
	infos, err := client.ReadDirContext(ctx, real)
	if err != nil {
		return Directory{}, fmt.Errorf(L("读取目录 %s 失败：%w"), real, err)
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		name := info.Name()
		if !validRemoteEntryName(name) {
			continue
		}
		entry := FileEntry{
			Name:      name,
			Path:      path.Join(real, name),
			Size:      info.Size(),
			Mode:      info.Mode().String(),
			ModTime:   info.ModTime(),
			IsDir:     info.IsDir(),
			IsSymlink: info.Mode()&os.ModeSymlink != 0,
		}
		if entry.IsSymlink {
			if target, statErr := client.Stat(entry.Path); statErr == nil {
				entry.IsDir = target.IsDir()
				entry.Size = target.Size()
			}
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	parent := ""
	if real != "/" {
		parent = path.Dir(real)
	}
	return Directory{Path: real, Home: home, Parent: parent, Entries: entries}, nil
}

// ChooseFiles shows the system's open dialog for files to upload.
func (f *Files) ChooseFiles(ctx context.Context) ([]string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   mygo.CallerWindow(ctx),
		Title:    L("选择要上传的文件"),
		Multiple: true,
	})
	return paths, err
}

// ChooseFolder shows the system's open dialog for a folder to upload.
func (f *Files) ChooseFolder(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    mygo.CallerWindow(ctx),
		Title:     L("选择要上传的文件夹"),
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// Download asks where to save a remote file and downloads it there. It
// returns the chosen path, or "" when the user canceled.
func (f *Files) Download(ctx context.Context, hostID, remotePath string) (string, error) {
	if f.isFTPHost(hostID) {
		return f.ftpDownloadCommand(ctx, hostID, remotePath)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return "", err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	info, err := client.Stat(remotePath)
	if err != nil {
		return "", fmt.Errorf(L("文件不存在：%s"), remotePath)
	}
	if info.IsDir() {
		name := path.Base(strings.TrimSuffix(remotePath, "/"))
		if name == "." || name == "/" || name == "" {
			name = "download"
		}
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      mygo.CallerWindow(ctx),
			Title:       L("保存文件夹压缩包"),
			DefaultPath: name + ".zip",
		})
		if err != nil || savePath == "" {
			return "", err
		}
		if err := f.DownloadFolder(ctx, hostID, remotePath, savePath); err != nil {
			return "", err
		}
		return savePath, nil
	}
	savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       L("保存到本地"),
		DefaultPath: path.Base(remotePath),
	})
	if err != nil || savePath == "" {
		return "", err
	}
	if err := f.DownloadTo(ctx, hostID, remotePath, savePath); err != nil {
		return "", err
	}
	return savePath, nil
}

// DownloadTo saves a remote file to an explicit local path. The UI uses this
// directly for both SFTP and FTP instead of going through a second save dialog.
func (f *Files) DownloadTo(ctx context.Context, hostID, remotePath, localPath string) error {
	if f.isFTPHost(hostID) {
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
		defer client.Close()
	}
	return downloadTo(ctx, client, remotePath, localPath)
}

// Upload asks for files and uploads them to remoteDir on one host.
func (f *Files) Upload(ctx context.Context, hostID, remoteDir string) (UploadReport, error) {
	paths, err := f.ChooseFiles(ctx)
	if err != nil {
		return UploadReport{}, err
	}
	if len(paths) == 0 {
		return UploadReport{}, nil
	}
	return f.UploadPaths(ctx, hostID, remoteDir, paths)
}

// UploadPaths uploads local files or folders to remoteDir without a dialog,
// e.g. for files dropped on the page.
func (f *Files) UploadPaths(ctx context.Context, hostID, remoteDir string, localPaths []string) (UploadReport, error) {
	if f.isFTPHost(hostID) {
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
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	report := UploadReport{}
	for _, item := range plan {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if err := copyLocalToRemote(ctx, client, item.Local, item.Remote, nil); err != nil {
			report.Failed = append(report.Failed, fmt.Sprintf("%s：%v", item.Local, err))
			continue
		}
		report.Uploaded = append(report.Uploaded, item.Remote)
	}
	if len(report.Failed) > 0 {
		return report, fmt.Errorf(L("%d 个文件上传失败"), len(report.Failed))
	}
	return report, nil
}

const maxEditableFileSize int64 = 32 << 20 // 32 MiB; the editor is line-oriented and the old 8 MiB limit rejected ordinary logs

// ReadText reads a remote text file for the built-in editor. It rejects
// files that are too large or binary rather than risking truncation or an
// unusable editor.
func (f *Files) ReadText(ctx context.Context, hostID, remotePath string) (FileDocument, error) {
	if f.isFTPHost(hostID) {
		return ftpReadText(ctx, f, hostID, remotePath)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return FileDocument{}, err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	info, err := client.Stat(remotePath)
	if err != nil {
		return FileDocument{}, fmt.Errorf(L("文件不存在：%s"), remotePath)
	}
	if info.IsDir() {
		return FileDocument{}, errors.New(L("这是文件夹，不能作为文本文件编辑"))
	}
	if !info.Mode().IsRegular() {
		return FileDocument{}, errors.New(L("这不是普通文件，不能作为文本文件编辑"))
	}
	if info.Size() > maxEditableFileSize {
		return FileDocument{}, fmt.Errorf(L("文件大小 %.1f MB，超过编辑上限 32 MB，请下载后编辑"), float64(info.Size())/(1<<20))
	}
	src, err := client.Open(remotePath)
	if err != nil {
		return FileDocument{}, fmt.Errorf(L("打开远程文件失败：%w"), err)
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxEditableFileSize+1))
	if err != nil {
		return FileDocument{}, fmt.Errorf(L("读取远程文件失败：%w"), err)
	}
	if int64(len(data)) > maxEditableFileSize {
		return FileDocument{}, errors.New(L("文件超过编辑上限 32 MB，请下载后编辑"))
	}
	text, encoding, decodeErr := textenc.DecodeEditableText(data)
	if decodeErr != nil {
		return FileDocument{}, decodeErr
	}
	return FileDocument{
		Path:     remotePath,
		Text:     text,
		Encoding: encoding,
		Size:     info.Size(),
		Mode:     info.Mode().String(),
		ModTime:  info.ModTime(),
		Revision: textRevision(data),
	}, nil
}

var errRemoteChanged = errors.New("remote file changed since it was opened")

// textRevision is a content hash used to detect a remote edit made while the
// file is open in the built-in editor. Hashing the bytes avoids missing a
// change that kept the same size and modification timestamp.
func textRevision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readRemoteTextBytes(client *sftp.Client, remotePath string) ([]byte, error) {
	src, err := client.Open(remotePath)
	if err != nil {
		return nil, fmt.Errorf(L("打开远程文件失败：%w"), err)
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxEditableFileSize+1))
	if err != nil {
		return nil, fmt.Errorf(L("读取远程文件失败：%w"), err)
	}
	if int64(len(data)) > maxEditableFileSize {
		return nil, errors.New(L("文件超过编辑上限 32 MB，请下载后编辑"))
	}
	return data, nil
}

// SaveText writes text back to a remote file. It opens an existing file
// without O_CREATE, so servers that check directory permissions on create
// still save files the login user owns, and keeps the inode's mode bits.
// Some SFTP deployments are read-only even though the login shell can
// write; when SFTP refuses the write, it falls back to cat over the
// existing SSH connection, as vi would.
func (f *Files) SaveText(ctx context.Context, hostID, remotePath, text string) error {
	_, err := f.SaveTextRevision(ctx, hostID, remotePath, text, "")
	return err
}

// SaveTextRevision is SaveText with an optional content revision. When
// expectedRevision is non-empty, the file is read back before writing and the
// save is refused if another program changed it after the editor loaded it.
// It returns the revision of the bytes now on disk.
func (f *Files) SaveTextRevision(ctx context.Context, hostID, remotePath, text, expectedRevision string) (string, error) {
	return f.SaveTextRevisionEncoded(ctx, hostID, remotePath, text, textenc.TextEncodingUTF8, expectedRevision)
}

// SaveTextRevisionEncoded preserves the encoding detected when the file was
// opened. Revision checks always hash the raw on-disk bytes, so switching a
// file's encoding is an explicit edit, not something that silently breaks
// concurrent-change detection.
func (f *Files) SaveTextRevisionEncoded(ctx context.Context, hostID, remotePath, text, encoding, expectedRevision string) (string, error) {
	if f.isFTPHost(hostID) {
		return ftpWriteTextRevisionEncoded(ctx, f, hostID, remotePath, text, encoding, expectedRevision)
	}
	encoded, err := textenc.EncodeEditableText(text, encoding)
	if err != nil {
		return "", err
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return "", err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	target, err := atomicfile.ResolveRemoteWriteTarget(client, remotePath)
	if err != nil {
		return "", err
	}
	info, err := client.Stat(target)
	if err != nil {
		return "", fmt.Errorf(L("文件不存在：%s"), remotePath)
	}
	if info.IsDir() {
		return "", errors.New(L("这是文件夹，不能保存为文本文件"))
	}
	if !info.Mode().IsRegular() {
		return "", errors.New(L("这不是普通文件，不能保存为文本文件"))
	}
	if expectedRevision != "" {
		current, err := readRemoteTextBytes(client, target)
		if err != nil {
			return "", err
		}
		if textRevision(current) != expectedRevision {
			return "", errRemoteChanged
		}
	}
	newRevision := textRevision(encoded)
	if err := writeRemoteText(client, remotePath, encoded); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		fallbackErr := f.writeTextViaShell(ctx, hostID, target, encoded)
		if fallbackErr == nil {
			return newRevision, nil
		}
		return "", fmt.Errorf(L("保存失败。SFTP 写入：%v；登录 Shell 写入：%v"), err, fallbackErr)
	}
	return newRevision, nil
}

// CreateFile creates an empty remote file, refusing to overwrite an existing
// path. If the SFTP server refuses the create request, it falls back to the
// login shell, whose directory permissions are the same ones vi sees.
func (f *Files) CreateFile(ctx context.Context, hostID, remotePath string) error {
	if f.isFTPHost(hostID) {
		return ftpCreateFile(ctx, f, hostID, remotePath)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	if _, err := client.Stat(remotePath); err == nil {
		return fmt.Errorf(L("文件已存在：%s"), remotePath)
	}
	if err := createRemoteFile(client, remotePath); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fallbackErr := f.createFileViaShell(ctx, hostID, remotePath)
		if fallbackErr == nil {
			return nil
		}
		return fmt.Errorf(L("创建文件失败。SFTP 写入：%v；登录 Shell 写入：%v"), err, fallbackErr)
	}
	return nil
}

func createRemoteFile(client *sftp.Client, remotePath string) error {
	dst, err := client.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	return dst.Close()
}

func (f *Files) createFileViaShell(ctx context.Context, hostID, remotePath string) error {
	conn, err := f.ensure(ctx, hostID)
	if err != nil {
		return err
	}
	client := conn.ClientSnapshot()
	if client == nil {
		return errors.New(L("未连接"))
	}
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	var stderr bytes.Buffer
	sess.Stderr = &stderr
	done := make(chan error, 1)
	go func() {
		done <- sess.Run("test ! -e " + ShellQuote(remotePath) + " && : > " + ShellQuote(remotePath))
	}()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	case <-ctx.Done():
		_ = sess.Close()
		<-done
		return ctx.Err()
	}
}

func writeRemoteText(client *sftp.Client, remotePath string, data []byte) error {
	target, err := atomicfile.ResolveRemoteWriteTarget(client, remotePath)
	if err != nil {
		return err
	}
	info, err := client.Stat(target)
	if err != nil {
		return err
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return errors.New(L("这不是普通文件，不能保存为文本文件"))
	}
	tmp, err := atomicfile.RemoteTempPath(target)
	if err != nil {
		return err
	}
	dst, err := client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = dst.Close()
			_ = client.Remove(tmp)
		}
	}()
	n, writeErr := dst.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		return writeErr
	}
	if err := dst.Close(); err != nil {
		return err
	}
	if mode := info.Mode().Perm(); mode != 0 {
		// Some SFTP servers do not implement chmod. The content is already
		// safe, so a permission-preservation failure should not reject the save.
		_ = client.Chmod(tmp, mode)
	}
	if err := atomicfile.RenameRemoteFile(client, tmp, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// writeTextViaShell writes through the login user's own shell. It is the
// fallback for SFTP servers that deny writes but allow the interactive
// shell, whose permissions match what vi sees.
func (f *Files) writeTextViaShell(ctx context.Context, hostID, remotePath string, data []byte) error {
	conn, err := f.ensure(ctx, hostID)
	if err != nil {
		return err
	}
	client := conn.ClientSnapshot()
	if client == nil {
		return errors.New(L("未连接"))
	}
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	sess.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	sess.Stderr = &stderr
	done := make(chan error, 1)
	tmp, err := atomicfile.RemoteTempPath(remotePath)
	if err != nil {
		return err
	}
	// Copy the old file to a sibling temporary path first: cp -p keeps its
	// mode (and, where permitted, ownership), then the new text overwrites the
	// temporary copy and rename replaces the original. A failed cat or mv
	// removes the temporary file and leaves the original untouched.
	command := "cp -p " + ShellQuote(remotePath) + " " + ShellQuote(tmp) +
		" && cat > " + ShellQuote(tmp) +
		" && mv -f " + ShellQuote(tmp) + " " + ShellQuote(remotePath) +
		" || { rm -f " + ShellQuote(tmp) + "; exit 1; }"
	go func() {
		done <- sess.Run(command)
	}()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return err
	case <-ctx.Done():
		_ = sess.Close()
		<-done
		return ctx.Err()
	}
}

// DownloadFolder writes a remote folder to a local ZIP archive, keeping the
// folder's name as the archive root. It streams each file instead of
// staging a full copy on disk.
func (f *Files) DownloadFolder(ctx context.Context, hostID, remotePath, localZip string) error {
	if f.isFTPHost(hostID) {
		return ftpDownloadFolder(ctx, f, hostID, remotePath, localZip)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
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
	name := safeRemoteArchiveName(path.Base(root))
	return atomicfile.WriteLocal(localZip, 0o644, func(dst *os.File) error {
		zw := zip.NewWriter(dst)
		rootHdr := &zip.FileHeader{Name: name + "/", Method: zip.Store}
		rootHdr.SetMode(info.Mode())
		rootHdr.Modified = info.ModTime()
		if _, err := zw.CreateHeader(rootHdr); err != nil {
			_ = zw.Close()
			return fmt.Errorf(L("写入 ZIP 目录失败：%w"), err)
		}
		zipErr := zipRemoteFolder(ctx, client, zw, root, name, nil, nil)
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

func zipRemoteFolder(ctx context.Context, client *sftp.Client, zw *zip.Writer, remoteDir, prefix string, progress func(rel string, n int64), check func() error) error {
	infos, err := client.ReadDir(remoteDir)
	if err != nil {
		return fmt.Errorf(L("读取目录 %s 失败：%w"), remoteDir, err)
	}
	for _, info := range infos {
		if err := ctx.Err(); err != nil {
			return errors.New(L("已取消"))
		}
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		}
		name := info.Name()
		if !validRemoteEntryName(name) {
			continue
		}
		remote := path.Join(remoteDir, name)
		rel := path.Join(prefix, name)
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if info.IsDir() {
			hdr := &zip.FileHeader{Name: rel + "/", Method: zip.Store}
			hdr.SetMode(info.Mode())
			hdr.Modified = info.ModTime()
			if _, err := zw.CreateHeader(hdr); err != nil {
				return fmt.Errorf(L("写入 ZIP 目录失败：%w"), err)
			}
			if err := zipRemoteFolder(ctx, client, zw, remote, rel, progress, check); err != nil {
				return err
			}
			continue
		}
		src, err := client.Open(remote)
		if err != nil {
			return fmt.Errorf(L("打开 %s 失败：%w"), remote, err)
		}
		hdr := &zip.FileHeader{Name: rel, Method: zip.Deflate}
		hdr.SetMode(info.Mode())
		hdr.Modified = info.ModTime()
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = src.Close()
			return fmt.Errorf(L("写入 ZIP 条目失败：%w"), err)
		}
		buf := make([]byte, 256*1024)
		for {
			if err := ctx.Err(); err != nil {
				_ = src.Close()
				return errors.New(L("已取消"))
			}
			if check != nil {
				if err := check(); err != nil {
					_ = src.Close()
					return err
				}
			}
			n, readErr := src.Read(buf)
			if n > 0 {
				if _, writeErr := w.Write(buf[:n]); writeErr != nil {
					_ = src.Close()
					return fmt.Errorf(L("写入 ZIP 条目失败：%w"), writeErr)
				}
				if progress != nil {
					progress(rel, int64(n))
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				_ = src.Close()
				return fmt.Errorf(L("读取 %s 失败：%w"), remote, readErr)
			}
		}
		if err := src.Close(); err != nil {
			return fmt.Errorf(L("关闭 %s 失败：%w"), remote, err)
		}
	}
	return nil
}

// Mkdir creates a remote directory.
func (f *Files) Mkdir(ctx context.Context, hostID, dir string) error {
	if f.isFTPHost(hostID) {
		return ftpMkdir(ctx, f, hostID, dir)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	if err := client.Mkdir(dir); err != nil {
		return fmt.Errorf(L("创建目录 %s 失败：%w"), dir, err)
	}
	return nil
}

// Remove deletes a remote file, or a folder with everything in it.
func (f *Files) Remove(ctx context.Context, hostID, remotePath string, recursive bool) error {
	if f.isFTPHost(hostID) {
		return ftpRemove(ctx, f, hostID, remotePath, recursive)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	info, err := client.Stat(remotePath)
	if err != nil {
		return fmt.Errorf(L("路径不存在：%s"), remotePath)
	}
	if info.IsDir() && !recursive {
		return errors.New(L("这是文件夹：确认删除时请使用递归删除"))
	}
	if info.IsDir() && strings.Trim(strings.TrimSpace(remotePath), "/") == "" {
		return errors.New(L("不能删除根目录"))
	}
	return removeAll(client, remotePath)
}

// Rename renames a remote file or folder.
func (f *Files) Rename(ctx context.Context, hostID, from, to string) error {
	if f.isFTPHost(hostID) {
		return ftpRename(ctx, f, hostID, from, to)
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return err
	}
	if owned {
		defer client.Close()
	}
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	if err := client.Rename(from, to); err != nil {
		return fmt.Errorf(L("重命名失败：%w"), err)
	}
	return nil
}

func expandRemoteHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return path.Join(home, p[2:])
	}
	return p
}

type UploadItem struct {
	Local  string
	Remote string
	Size   int64
}

// UploadConflict is a remote path that an upload would replace.
type UploadConflict struct {
	Name   string
	Remote string
	IsDir  bool
}

// UploadConflicts reports files that an upload would replace. Folders may
// merge when the remote path is already a directory; only a file-vs-file (or
// file-vs-folder) collision is destructive. Walking the local tree costs one
// stat per entry on the remote side, but a top-level-only check would either
// block safe folder merges or silently overwrite a nested file, and neither is
// acceptable for the "do not overwrite" confirmation.
func (f *Files) UploadConflicts(ctx context.Context, hostID, remoteDir string, localPaths []string) ([]UploadConflict, error) {
	if f.isFTPHost(hostID) || len(localPaths) == 0 {
		return nil, nil
	}
	client, owned, err := f.openTransferClient(ctx, hostID)
	if err != nil {
		return nil, err
	}
	if owned {
		defer client.Close()
	}
	return uploadConflictsWithClient(ctx, client, remoteDir, localPaths)
}

func uploadConflictsWithClient(ctx context.Context, client *sftp.Client, remoteDir string, localPaths []string) ([]UploadConflict, error) {
	base := strings.TrimSpace(remoteDir)
	if base == "" {
		base = "."
	}
	if strings.HasPrefix(base, "~") {
		if home, homeErr := client.RealPath("."); homeErr == nil {
			base = expandRemoteHome(base, home)
		}
	}
	seen := map[string]bool{}
	var out []UploadConflict
	add := func(name, remote string, remoteIsDir bool) {
		if seen[remote] {
			return
		}
		seen[remote] = true
		out = append(out, UploadConflict{Name: name, Remote: remote, IsDir: remoteIsDir})
	}
	check := func(name, remote string, localIsDir bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, statErr := client.Stat(remote)
		switch {
		case statErr == nil:
			// A local directory may merge into an existing remote directory.
			if localIsDir && info.IsDir() {
				return nil
			}
			add(name, remote, info.IsDir())
			return nil
		case isRemoteNotExist(statErr):
			return nil
		default:
			return fmt.Errorf(L("检查远端 %s 失败：%w"), remote, statErr)
		}
	}
	for _, local := range localPaths {
		root, err := os.Stat(local)
		if err != nil {
			continue
		}
		rootRemote := path.Join(base, filepath.Base(local))
		if !root.IsDir() {
			if err := check(filepath.Base(local), rootRemote, false); err != nil {
				return nil, err
			}
			continue
		}
		walkErr := filepath.WalkDir(local, func(current string, entry os.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf(L("读取本地 %s 失败：%w"), current, err)
			}
			if current == local {
				return nil
			}
			rel, relErr := filepath.Rel(local, current)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			info, infoErr := entry.Info()
			if infoErr != nil {
				return infoErr
			}
			name := filepath.ToSlash(filepath.Join(filepath.Base(local), rel))
			return check(name, path.Join(rootRemote, rel), info.IsDir())
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	return out, nil
}

func isRemoteNotExist(err error) bool {
	var status *sftp.StatusError
	if errors.As(err, &status) {
		return status.FxCode() == sftp.ErrSSHFxNoSuchFile
	}
	return os.IsNotExist(err)
}

func buildUploadPlan(localPaths []string, remoteDir string) ([]UploadItem, error) {
	base := strings.TrimSpace(remoteDir)
	if base == "" {
		base = "."
	}
	var plan []UploadItem
	for _, local := range localPaths {
		info, err := os.Stat(local)
		if err != nil {
			return nil, fmt.Errorf(L("无法读取 %s：%w"), local, err)
		}
		if info.IsDir() {
			name := filepath.Base(local)
			err := filepath.WalkDir(local, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				fileInfo, err := d.Info()
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(local, p)
				if err != nil {
					return err
				}
				plan = append(plan, UploadItem{
					Local:  p,
					Remote: path.Join(base, name, filepath.ToSlash(rel)),
					Size:   fileInfo.Size(),
				})
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf(L("遍历 %s 失败：%w"), local, err)
			}
			continue
		}
		plan = append(plan, UploadItem{
			Local:  local,
			Remote: path.Join(base, filepath.Base(local)),
			Size:   info.Size(),
		})
	}
	if len(plan) == 0 {
		return nil, errors.New(L("没有可上传的文件"))
	}
	sort.Slice(plan, func(i, j int) bool { return plan[i].Remote < plan[j].Remote })
	for i := 1; i < len(plan); i++ {
		if plan[i].Remote == plan[i-1].Remote {
			return nil, fmt.Errorf(L("%s 和 %s 上传后都是 %s，会互相覆盖；请把文件改成不同的名字"), plan[i-1].Local, plan[i].Local, plan[i].Remote)
		}
	}
	return plan, nil
}

func copyLocalToRemote(ctx context.Context, client *sftp.Client, local, remote string, progress func(sent, size int64)) error {
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	info, err := os.Stat(local)
	if err != nil {
		return fmt.Errorf(L("读取 %s 失败：%w"), local, err)
	}
	if err := mkdirAll(client, path.Dir(remote)); err != nil {
		return err
	}
	target, err := atomicfile.ResolveRemoteWriteTarget(client, remote)
	if err != nil {
		return err
	}
	tmp, err := atomicfile.RemoteTempPath(target)
	if err != nil {
		return err
	}
	dst, err := client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return fmt.Errorf(L("创建远程临时文件 %s 失败：%w"), tmp, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = dst.Close()
			_ = client.Remove(tmp)
		}
	}()
	src, err := os.Open(local)
	if err != nil {
		return fmt.Errorf(L("打开 %s 失败：%w"), local, err)
	}
	defer src.Close()
	size := info.Size()
	var sent int64
	buf := make([]byte, 256*1024)
	var copyErr error
	for {
		if err := ctx.Err(); err != nil {
			copyErr = errors.New(L("已取消"))
			break
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				copyErr = fmt.Errorf(L("写入 %s 失败：%w"), remote, writeErr)
				break
			}
			sent += int64(n)
			if progress != nil {
				progress(sent, size)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			copyErr = readErr
			break
		}
	}
	if copyErr == nil {
		copyErr = dst.Close()
	}
	if copyErr != nil {
		return copyErr
	}
	if info.Mode().Perm() != 0 {
		_ = client.Chmod(tmp, info.Mode().Perm())
	}
	if err := atomicfile.RenameRemoteFile(client, tmp, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func downloadTo(ctx context.Context, client *sftp.Client, remote, local string) error {
	stopCancel := CloseSFTPOnCancel(ctx, client)
	defer stopCancel()
	src, err := client.Open(remote)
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
	return atomicfile.WriteLocal(local, info.Mode(), func(dst *os.File) error {
		buf := make([]byte, 256*1024)
		for {
			if err := ctx.Err(); err != nil {
				return errors.New(L("已取消"))
			}
			n, readErr := src.Read(buf)
			if n > 0 {
				if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
					return fmt.Errorf(L("写入本地文件失败：%w"), writeErr)
				}
			}
			if readErr == io.EOF {
				return nil
			}
			if readErr != nil {
				return fmt.Errorf(L("读取远程文件失败：%w"), readErr)
			}
		}
	})
}

func mkdirAll(client *sftp.Client, dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." || dir == "/" {
		return nil
	}
	if info, err := client.Stat(dir); err == nil {
		if info.IsDir() {
			return nil
		}
		return fmt.Errorf(L("%s 已存在且不是目录"), dir)
	}
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	cur := ""
	if strings.HasPrefix(dir, "/") {
		cur = "/"
	}
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = path.Join(cur, part)
		if info, err := client.Stat(cur); err == nil {
			if info.IsDir() {
				continue
			}
			return fmt.Errorf(L("%s 已存在且不是目录"), cur)
		}
		if err := client.Mkdir(cur); err != nil {
			if info, statErr := client.Stat(cur); statErr == nil && info.IsDir() {
				continue
			}
			return fmt.Errorf(L("创建远程目录 %s 失败：%w"), cur, err)
		}
	}
	return nil
}

// removeAll deletes a remote tree without following symbolic links. Stat
// follows links, so a link to a directory would otherwise be read and emptied
// through the link: a script that leaves `ln -s /data/logs ./logs` in its work
// directory would have /data/logs wiped at cleanup. Lstat sees the link itself
// and only the link is removed.
func removeAll(client *sftp.Client, remotePath string) error {
	info, err := client.Lstat(remotePath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return client.Remove(remotePath)
	}
	entries, err := client.ReadDir(remotePath)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !validRemoteEntryName(entry.Name()) {
			return fmt.Errorf(L("远端目录包含非法文件名：%s"), entry.Name())
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			if err := client.Remove(path.Join(remotePath, entry.Name())); err != nil {
				return err
			}
			continue
		}
		if err := removeAll(client, path.Join(remotePath, entry.Name())); err != nil {
			return err
		}
	}
	return client.RemoveDirectory(remotePath)
}
