package atomicfile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"

	"github.com/wuhen8/fletra/internal/i18n"
)

var atomicTempSeq atomic.Uint64

func TempSuffix() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), atomicTempSeq.Add(1))
}

// RemoteTempPath returns a sibling of the destination. Keeping the temporary
// file in the same directory means the final rename never crosses a
// filesystem boundary, which is the only case rename cannot replace atomically.
func RemoteTempPath(remote string) (string, error) {
	remote = strings.TrimSpace(remote)
	if remote == "" || strings.HasSuffix(remote, "/") {
		return "", errors.New(i18n.L("远程路径无效"))
	}
	dir, name := path.Split(remote)
	if name == "" || name == "." || name == ".." {
		return "", errors.New(i18n.L("远程路径无效"))
	}
	return path.Join(dir, "."+name+".fletra-tmp-"+TempSuffix()), nil
}

// WriteLocal writes through a sibling temporary file and renames only
// after the data is on disk. A failed transfer therefore leaves the previous
// local file intact instead of truncating it to a half-written file.
func WriteLocal(local string, mode os.FileMode, write func(*os.File) error) error {
	return WriteLocalNotify(local, mode, nil, write)
}

// WriteLocalNotify also reports the temporary sibling path before
// writing, so a queued transfer can delete it when the user cancels.
func WriteLocalNotify(local string, mode os.FileMode, onTemp func(string), write func(*os.File) error) (err error) {
	if local == "" {
		return errors.New(i18n.L("本地路径无效"))
	}
	dir := filepath.Dir(local)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf(i18n.L("创建本地目录失败：%w"), err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(local)+".fletra-*")
	if err != nil {
		return fmt.Errorf(i18n.L("创建临时文件失败：%w"), err)
	}
	name := tmp.Name()
	if onTemp != nil {
		onTemp(name)
	}
	closed := false
	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		if err != nil {
			_ = os.Remove(name)
		}
	}()
	if err = write(tmp); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf(i18n.L("写入本地文件失败：%w"), err)
	}
	if mode != 0 {
		if err = tmp.Chmod(mode.Perm()); err != nil {
			return fmt.Errorf(i18n.L("设置本地文件权限失败：%w"), err)
		}
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf(i18n.L("关闭本地文件失败：%w"), err)
	}
	closed = true
	if err = os.Rename(name, local); err != nil {
		return fmt.Errorf(i18n.L("替换本地文件 %s 失败：%w"), local, err)
	}
	if onTemp != nil {
		onTemp("")
	}
	return nil
}

// ResolveRemoteWriteTarget follows an existing symlink to the real file so an
// atomic replace keeps the link instead of silently turning it into a regular
// file. Missing paths are returned unchanged for creation.
func ResolveRemoteWriteTarget(client *sftp.Client, remote string) (string, error) {
	p := remote
	for depth := 0; depth < 8; depth++ {
		info, err := client.Lstat(p)
		if err != nil {
			return p, nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return p, nil
		}
		link, err := client.ReadLink(p)
		if err != nil {
			return "", err
		}
		if !path.IsAbs(link) {
			link = path.Join(path.Dir(p), link)
		}
		p = path.Clean(link)
	}
	return "", errors.New(i18n.L("符号链接层级过深，无法保存"))
}

// RenameRemoteFile replaces the destination with the temporary file. OpenSSH
// supports POSIX rename; older servers only implement the standard v3 rename.
func RenameRemoteFile(client *sftp.Client, from, to string) error {
	if err := client.PosixRename(from, to); err == nil {
		return nil
	}
	if err := client.Rename(from, to); err == nil {
		return nil
	}
	return errors.New(i18n.L("替换远程文件失败"))
}
