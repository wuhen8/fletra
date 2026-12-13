package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/jlaffaye/ftp"

	"github.com/wuhen8/fletra/internal/atomicfile"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/textenc"
)

func (f *Files) isFTPHost(hostID string) bool {
	hc, err := f.app.Store.Host(hostID)
	return err == nil && hostproto.IsFTP(hc.Protocol)
}

// openFTP creates one short-lived FTP control connection. FTP is stateless in
// this client: each browse, edit or transfer operation gets its own session,
// which avoids sharing one control channel across background work.
func (f *Files) openFTP(ctx context.Context, hostID string) (*ftp.ServerConn, error) {
	hc, err := f.app.Store.Host(hostID)
	if err != nil {
		return nil, err
	}
	if !hostproto.IsFTP(hc.Protocol) {
		return nil, errors.New(L("该主机不是 FTP 主机"))
	}
	port := hc.Port
	if port == 0 {
		port = hostproto.DefaultPort(hc.Protocol)
	}
	addr := net.JoinHostPort(strings.TrimSpace(hc.Address), strconv.Itoa(port))
	user := strings.TrimSpace(hc.Username)
	if user == "" {
		user = "anonymous"
	}
	password := f.app.Store.Vault().Get(hostPasswordKey(hostID))
	options := []ftp.DialOption{ftp.DialWithContext(ctx), ftp.DialWithTimeout(20 * time.Second)}
	if hc.FTPS {
		options = append(options, ftp.DialWithExplicitTLS(&tls.Config{
			ServerName: strings.TrimSpace(hc.Address),
			MinVersion: tls.VersionTLS12,
		}))
	}
	client, err := ftp.Dial(addr, options...)
	if err != nil {
		return nil, fmt.Errorf(L("连接 FTP 失败：%w"), err)
	}
	if err := client.Login(user, password); err != nil {
		_ = client.Quit()
		return nil, fmt.Errorf(L("FTP 登录失败：%w"), err)
	}
	_ = client.Type(ftp.TransferTypeBinary)
	return client, nil
}

func ftpEntryInfo(client *ftp.ServerConn, remotePath string) (*ftp.Entry, error) {
	if remotePath == "" {
		remotePath = "/"
	}
	if e, err := client.GetEntry(remotePath); err == nil {
		return e, nil
	}
	if remotePath == "/" {
		return &ftp.Entry{Name: "/", Type: ftp.EntryTypeFolder}, nil
	}
	parent := path.Dir(remotePath)
	entries, err := client.List(parent)
	if err != nil {
		return nil, err
	}
	name := path.Base(remotePath)
	for _, e := range entries {
		if e.Name == name {
			return e, nil
		}
	}
	return nil, fmt.Errorf(L("文件不存在：%s"), remotePath)
}

func ftpModeString(e *ftp.Entry) string {
	switch e.Type {
	case ftp.EntryTypeFolder:
		return "drwxr-xr-x"
	case ftp.EntryTypeLink:
		return "lrwxrwxrwx"
	default:
		return "-rw-r--r--"
	}
}

func ftpIsDir(e *ftp.Entry) bool { return e.Type == ftp.EntryTypeFolder }

func ftpList(ctx context.Context, f *Files, hostID, dir, knownHome string) (Directory, error) {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return Directory{}, err
	}
	defer client.Quit()
	home := knownHome
	if home == "" {
		home, err = client.CurrentDir()
		if err != nil || home == "" {
			home = "/"
		}
	}
	if dir == "" {
		dir = home
	}
	dir = expandRemoteHome(dir, home)
	if !path.IsAbs(dir) {
		dir = path.Join(home, dir)
	}
	real := path.Clean(dir)
	infos, err := client.List(real)
	if err != nil {
		return Directory{}, fmt.Errorf(L("读取目录 %s 失败：%w"), real, err)
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		if !validRemoteEntryName(info.Name) {
			continue
		}
		entries = append(entries, FileEntry{
			Name:      info.Name,
			Path:      path.Join(real, info.Name),
			Size:      int64(info.Size),
			Mode:      ftpModeString(info),
			ModTime:   info.Time,
			IsDir:     ftpIsDir(info),
			IsSymlink: info.Type == ftp.EntryTypeLink,
		})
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

func ftpDownloadTo(ctx context.Context, client *ftp.ServerConn, remote, local string) error {
	src, err := client.Retr(remote)
	if err != nil {
		return fmt.Errorf(L("打开远程文件失败：%w"), err)
	}
	defer src.Close()
	return atomicfile.WriteLocal(local, 0o644, func(dst *os.File) error {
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

func ftpMkdirAll(client *ftp.ServerConn, dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." || dir == "/" {
		return nil
	}
	abs := strings.HasPrefix(dir, "/")
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	cur := ""
	if abs {
		cur = "/"
	}
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		cur = path.Join(cur, part)
		if e, err := ftpEntryInfo(client, cur); err == nil {
			if ftpIsDir(e) {
				continue
			}
			return fmt.Errorf(L("%s 已存在且不是目录"), cur)
		}
		if err := client.MakeDir(cur); err != nil {
			if e, statErr := ftpEntryInfo(client, cur); statErr == nil && ftpIsDir(e) {
				continue
			}
			return fmt.Errorf(L("创建远程目录 %s 失败：%w"), cur, err)
		}
	}
	return nil
}

func ftpUploadPaths(ctx context.Context, f *Files, hostID, remoteDir string, localPaths []string) (UploadReport, error) {
	if len(localPaths) == 0 {
		return UploadReport{}, errors.New(L("没有要上传的文件"))
	}
	plan, err := buildUploadPlan(localPaths, remoteDir)
	if err != nil {
		return UploadReport{}, err
	}
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return UploadReport{}, err
	}
	defer client.Quit()
	report := UploadReport{}
	for _, item := range plan {
		if err := ctx.Err(); err != nil {
			return report, errors.New(L("已取消"))
		}
		src, err := os.Open(item.Local)
		if err != nil {
			report.Failed = append(report.Failed, fmt.Sprintf("%s：%v", item.Local, err))
			continue
		}
		err = func() error {
			defer src.Close()
			if err := ftpMkdirAll(client, path.Dir(item.Remote)); err != nil {
				return err
			}
			tmp, err := atomicfile.RemoteTempPath(item.Remote)
			if err != nil {
				return err
			}
			if err := client.Stor(tmp, src); err != nil {
				_ = client.Delete(tmp)
				return err
			}
			if err := client.Rename(tmp, item.Remote); err != nil {
				_ = client.Delete(tmp)
				return err
			}
			return nil
		}()
		if err != nil {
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

func ftpReadText(ctx context.Context, f *Files, hostID, remotePath string) (FileDocument, error) {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return FileDocument{}, err
	}
	defer client.Quit()
	info, err := ftpEntryInfo(client, remotePath)
	if err != nil {
		return FileDocument{}, err
	}
	if ftpIsDir(info) {
		return FileDocument{}, errors.New(L("这是文件夹，不能作为文本文件编辑"))
	}
	if info.Type != ftp.EntryTypeFile {
		return FileDocument{}, errors.New(L("这不是普通文件，不能作为文本文件编辑"))
	}
	if int64(info.Size) > maxEditableFileSize {
		return FileDocument{}, fmt.Errorf(L("文件大小 %.1f MB，超过编辑上限 32 MB，请下载后编辑"), float64(info.Size)/(1<<20))
	}
	src, err := client.Retr(remotePath)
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
	return FileDocument{Path: remotePath, Text: text, Encoding: encoding, Size: int64(info.Size), Mode: ftpModeString(info), ModTime: info.Time, Revision: textRevision(data)}, nil
}

func ftpWriteTextRevisionEncoded(ctx context.Context, f *Files, hostID, remotePath, text, encoding, expectedRevision string) (string, error) {
	encoded, err := textenc.EncodeEditableText(text, encoding)
	if err != nil {
		return "", err
	}
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return "", err
	}
	defer client.Quit()
	info, err := ftpEntryInfo(client, remotePath)
	if err != nil {
		return "", err
	}
	if ftpIsDir(info) {
		return "", errors.New(L("这是文件夹，不能保存为文本文件"))
	}
	if info.Type != ftp.EntryTypeFile {
		return "", errors.New(L("这不是普通文件，不能保存为文本文件"))
	}
	if expectedRevision != "" {
		current, err := readFTPTextBytes(client, remotePath)
		if err != nil {
			return "", err
		}
		if textRevision(current) != expectedRevision {
			return "", errRemoteChanged
		}
	}
	newRevision := textRevision(encoded)
	tmp, err := atomicfile.RemoteTempPath(remotePath)
	if err != nil {
		return "", err
	}
	if err := client.Stor(tmp, bytes.NewReader(encoded)); err != nil {
		_ = client.Delete(tmp)
		return "", fmt.Errorf(L("FTP 写入失败：%w"), err)
	}
	if err := client.Rename(tmp, remotePath); err != nil {
		_ = client.Delete(tmp)
		return "", fmt.Errorf(L("FTP 替换文件失败：%w"), err)
	}
	return newRevision, nil
}

func readFTPTextBytes(client *ftp.ServerConn, remotePath string) ([]byte, error) {
	src, err := client.Retr(remotePath)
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

func ftpCreateFile(ctx context.Context, f *Files, hostID, remotePath string) error {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return err
	}
	defer client.Quit()
	if _, err := ftpEntryInfo(client, remotePath); err == nil {
		return fmt.Errorf(L("文件已存在：%s"), remotePath)
	}
	if err := client.Stor(remotePath, strings.NewReader("")); err != nil {
		return fmt.Errorf(L("FTP 创建文件失败：%w"), err)
	}
	return nil
}

func ftpMkdir(ctx context.Context, f *Files, hostID, dir string) error {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return err
	}
	defer client.Quit()
	if err := client.MakeDir(dir); err != nil {
		return fmt.Errorf(L("创建目录 %s 失败：%w"), dir, err)
	}
	return nil
}

func ftpRemove(ctx context.Context, f *Files, hostID, remotePath string, recursive bool) error {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return err
	}
	defer client.Quit()
	info, err := ftpEntryInfo(client, remotePath)
	if err != nil {
		return fmt.Errorf(L("路径不存在：%s"), remotePath)
	}
	if ftpIsDir(info) {
		if !recursive {
			return errors.New(L("这是文件夹：确认删除时请使用递归删除"))
		}
		if strings.Trim(remotePath, "/") == "" {
			return errors.New(L("不能删除根目录"))
		}
		if err := ftpRemoveAll(client, remotePath); err != nil {
			return fmt.Errorf(L("删除目录失败：%w"), err)
		}
		return nil
	}
	if err := client.Delete(remotePath); err != nil {
		return fmt.Errorf(L("删除文件失败：%w"), err)
	}
	return nil
}

// ftpRemoveAll recursively removes a directory without trusting server-supplied
// entry names. The FTP client library's RemoveDirRecur joins names from List
// and would follow a malicious `..` name outside the selected tree.
func ftpRemoveAll(client *ftp.ServerConn, dir string) error {
	infos, err := client.List(dir)
	if err != nil {
		return err
	}
	for _, info := range infos {
		if !validRemoteEntryName(info.Name) {
			return fmt.Errorf(L("远端目录包含非法文件名：%s"), info.Name)
		}
		p := path.Join(dir, info.Name)
		if info.Type == ftp.EntryTypeLink {
			if err := client.Delete(p); err != nil {
				return err
			}
			continue
		}
		if ftpIsDir(info) {
			if err := ftpRemoveAll(client, p); err != nil {
				return err
			}
			continue
		}
		if err := client.Delete(p); err != nil {
			return err
		}
	}
	return client.RemoveDir(dir)
}

func ftpRename(ctx context.Context, f *Files, hostID, from, to string) error {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return err
	}
	defer client.Quit()
	if err := client.Rename(from, to); err != nil {
		return fmt.Errorf(L("重命名失败：%w"), err)
	}
	return nil
}

func ftpDownloadFolder(ctx context.Context, f *Files, hostID, remotePath, localZip string) error {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return err
	}
	defer client.Quit()
	info, err := ftpEntryInfo(client, remotePath)
	if err != nil {
		return fmt.Errorf(L("文件夹不存在：%s"), remotePath)
	}
	if !ftpIsDir(info) {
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
		rootHdr.SetMode(0o755)
		rootHdr.Modified = info.Time
		if _, err := zw.CreateHeader(rootHdr); err != nil {
			_ = zw.Close()
			return fmt.Errorf(L("写入 ZIP 目录失败：%w"), err)
		}
		zipErr := zipFTPFolder(ctx, client, zw, root, name)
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

func zipFTPFolder(ctx context.Context, client *ftp.ServerConn, zw *zip.Writer, remoteDir, prefix string) error {
	infos, err := client.List(remoteDir)
	if err != nil {
		return fmt.Errorf(L("读取目录 %s 失败：%w"), remoteDir, err)
	}
	for _, info := range infos {
		if err := ctx.Err(); err != nil {
			return errors.New(L("已取消"))
		}
		name := info.Name
		if !validRemoteEntryName(name) {
			continue
		}
		remote := path.Join(remoteDir, name)
		rel := path.Join(prefix, name)
		if info.Type == ftp.EntryTypeLink {
			continue
		}
		if ftpIsDir(info) {
			hdr := &zip.FileHeader{Name: rel + "/", Method: zip.Store}
			hdr.SetMode(0o755)
			hdr.Modified = info.Time
			if _, err := zw.CreateHeader(hdr); err != nil {
				return fmt.Errorf(L("写入 ZIP 目录失败：%w"), err)
			}
			if err := zipFTPFolder(ctx, client, zw, remote, rel); err != nil {
				return err
			}
			continue
		}
		src, err := client.Retr(remote)
		if err != nil {
			return fmt.Errorf(L("打开 %s 失败：%w"), remote, err)
		}
		hdr := &zip.FileHeader{Name: rel, Method: zip.Deflate}
		hdr.SetMode(0o644)
		hdr.Modified = info.Time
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
			n, readErr := src.Read(buf)
			if n > 0 {
				if _, writeErr := w.Write(buf[:n]); writeErr != nil {
					_ = src.Close()
					return fmt.Errorf(L("写入 ZIP 条目失败：%w"), writeErr)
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

func (f *Files) ftpDownloadCommand(ctx context.Context, hostID, remotePath string) (string, error) {
	client, err := f.openFTP(ctx, hostID)
	if err != nil {
		return "", err
	}
	info, err := ftpEntryInfo(client, remotePath)
	_ = client.Quit()
	if err != nil {
		return "", fmt.Errorf(L("文件不存在：%s"), remotePath)
	}
	if ftpIsDir(info) {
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
		return savePath, ftpDownloadFolder(ctx, f, hostID, remotePath, savePath)
	}
	savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       L("保存到本地"),
		DefaultPath: path.Base(remotePath),
	})
	if err != nil || savePath == "" {
		return "", err
	}
	client, err = f.openFTP(ctx, hostID)
	if err != nil {
		return "", err
	}
	defer client.Quit()
	return savePath, ftpDownloadTo(ctx, client, remotePath, savePath)
}
