package service

import (
	"context"

	"github.com/wuhen8/fletra/internal/auth"
)

func NewHosts(app *App) *Hosts { return &Hosts{app: app} }

func NewCredentials(app *App) *Credentials { return &Credentials{app: app} }

func NewSessions(app *App) *Sessions { return &Sessions{app: app} }

func NewBatch(app *App) *Batch { return &Batch{app: app} }

func NewFiles(app *App) *Files { return &Files{app: app} }

func NewFilesAt(app *App, key string) *Files { return &Files{app: app, connKey: key} }

// ConnectAll is the exported streaming form used by the UI.
func (b *Batch) ConnectAll(ctx context.Context, hostIDs []string, override *auth.Override, emit func(ConnectResult) error) error {
	return b.connectAll(ctx, hostIDs, override, emit)
}

func (b *Batch) ExecAllAs(ctx context.Context, hostIDs []string, command, as string, emit func(ExecEvent) error) error {
	return b.execAllAs(ctx, hostIDs, command, as, emit)
}

func (b *Batch) UploadAll(ctx context.Context, hostIDs []string, remoteDir string, localPaths []string, emit func(UploadEvent) error) error {
	return b.uploadAll(ctx, hostIDs, remoteDir, localPaths, emit)
}

func (b *Batch) UploadAllWithOverwrite(ctx context.Context, hostIDs []string, remoteDir string, localPaths []string, overwrite bool, emit func(UploadEvent) error) error {
	return b.uploadAllWithOverwrite(ctx, hostIDs, remoteDir, localPaths, overwrite, emit)
}

func (b *Batch) ExecAll(ctx context.Context, hostIDs []string, command string, emit func(ExecEvent) error) error {
	return b.execAll(ctx, hostIDs, command, emit)
}
