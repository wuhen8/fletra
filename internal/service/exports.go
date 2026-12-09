package service

import (
	"context"

	"github.com/pkg/sftp"
)

// Exported forms for the UI layer.

func RemoveAll(client *sftp.Client, remotePath string) error { return removeAll(client, remotePath) }

func MkdirAll(client *sftp.Client, dir string) error { return mkdirAll(client, dir) }

func CopyLocalToRemote(ctx context.Context, client *sftp.Client, local, remote string, progress func(sent, size int64)) error {
	return copyLocalToRemote(ctx, client, local, remote, progress)
}

func BuildUploadPlan(localPaths []string, remoteDir string) ([]UploadItem, error) {
	return buildUploadPlan(localPaths, remoteDir)
}

func DownloadTo(ctx context.Context, client *sftp.Client, remote, local string) error {
	return downloadTo(ctx, client, remote, local)
}

var (
	ErrRemoteChanged     = errRemoteChanged
	ErrTransferPaused    = errTransferPaused
	ErrTransferCancelled = errTransferCancelled
)

func DefaultSSHConfigPath() string { return defaultSSHConfigPath() }

func LocalSSHUser() string { return localSSHUser() }

func RemoteTransferPart(remote string, taskID, generation int) string {
	return remoteTransferPart(remote, taskID, generation)
}

func LocalTransferPart(local string, taskID, generation int) string {
	return localTransferPart(local, taskID, generation)
}
