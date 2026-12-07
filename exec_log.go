package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ExecLogEntry is one command execution, whether it ran on one host or as
// part of a batch. The file is JSON Lines so appending one run never rewrites
// the history of the others.
type ExecLogEntry struct {
	ID          string    `json:"id"`
	RunID       string    `json:"runId"`
	Kind        string    `json:"kind"` // single, batch or task
	FlowID      string    `json:"flowId,omitempty"`
	FlowName    string    `json:"flowName,omitempty"`
	TaskID      string    `json:"taskId,omitempty"`
	TaskName    string    `json:"taskName,omitempty"`
	RunAs       string    `json:"runAs,omitempty"` // user or root
	HostID      string    `json:"hostId"`
	HostName    string    `json:"hostName"`
	Group       string    `json:"group,omitempty"`
	HostIP      string    `json:"hostIp,omitempty"`
	Port        int       `json:"port,omitempty"`
	Address     string    `json:"address,omitempty"`
	Username    string    `json:"username,omitempty"`
	Command     string    `json:"command"`
	Stdout      string    `json:"stdout,omitempty"`
	Stderr      string    `json:"stderr,omitempty"`
	ExitCode    int       `json:"exitCode"`
	Status      string    `json:"status"` // exit, error, stopped, done
	ExecStarted bool      `json:"execStarted,omitempty"`
	Error       string    `json:"error,omitempty"`
	ArtifactErr string    `json:"artifactErr,omitempty"`
	StartedAt   time.Time `json:"startedAt"`
	DurationMs  int64     `json:"durationMs"`
}

const (
	execLogMaxText = 1 << 20 // keep one output field readable, not unbounded
)

var execLogSeq uint64
var execLogSeqMu sync.Mutex

func nextExecLogID() string {
	execLogSeqMu.Lock()
	execLogSeq++
	n := execLogSeq
	execLogSeqMu.Unlock()
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), n)
}

func clipLogText(s string) string {
	if len(s) <= execLogMaxText {
		return s
	}
	return s[:execLogMaxText] + L("\n…（输出过长，已截断）")
}

// logTemplateValue replaces the supported variables in the file name template.
func logTemplateValue(template string, e ExecLogEntry) string {
	when := e.StartedAt
	if when.IsZero() {
		when = time.Now()
	}
	host := e.HostName
	if strings.TrimSpace(host) == "" {
		host = e.HostID
	}
	task := e.TaskName
	taskID := e.TaskID
	r := strings.NewReplacer(
		"${date}", when.Format("2006-01-02"),
		"${time}", when.Format("15-04-05"),
		"${datetime}", when.Format("2006-01-02_15-04-05"),
		"${host}", host,
		"${hostid}", e.HostID,
		"${address}", e.Address,
		"${group}", e.Group,
		"${user}", e.Username,
		"${runas}", e.RunAs,
		"${kind}", e.Kind,
		"${runid}", e.RunID,
		"${task}", task,
		"${taskid}", taskID,
		"${status}", e.Status,
	)
	return r.Replace(template)
}

func safeLogFileName(name string) string {
	// File name templates may contain values such as ${task}, which can
	// legitimately include a slash. Sanitize separators instead of taking
	// filepath.Base, otherwise everything before the slash is lost.
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == ".." {
		return "execution.log"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' ||
			r == '<' || r == '>' || r == '|' || unicode.IsControl(r) || unicode.IsSpace(r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "execution.log"
	}
	return b.String()
}

// resolveLogFilePath expands the configured directory and file name for one
// entry. It is also used by the settings preview.
func resolveLogFilePath(dir, name string, entry ExecLogEntry) (string, error) {
	dir = strings.TrimSpace(dir)
	name = strings.TrimSpace(name)
	if dir == "" {
		return "", errors.New(L("请先指定日志目录"))
	}
	if name == "" {
		return "", errors.New(L("请先指定日志文件名"))
	}
	dir = expandHome(dir)
	if !filepath.IsAbs(dir) {
		return "", errors.New(L("日志目录需为绝对路径，可用 ~/ 开头"))
	}
	name = safeLogFileName(logTemplateValue(name, entry))
	return filepath.Join(dir, name), nil
}

func (a *App) ExecLogFilePath(entry ExecLogEntry, settings Settings) (string, error) {
	return resolveLogFilePath(settings.LogDir, settings.LogFileName, entry)
}

// TaskLogFilePath resolves the success or failure orchestration log path.
func (a *App) TaskLogFilePath(entry ExecLogEntry, settings Settings, success bool) (string, error) {
	if success {
		return resolveLogFilePath(settings.TaskLogSuccessDir, settings.TaskLogSuccessName, entry)
	}
	return resolveLogFilePath(settings.TaskLogFailureDir, settings.TaskLogFailureName, entry)
}

func (a *App) appendLogEntry(path string, e ExecLogEntry) error {
	if e.ID == "" {
		e.ID = nextExecLogID()
	}
	if e.StartedAt.IsZero() {
		e.StartedAt = time.Now()
	}
	e.Stdout = clipLogText(e.Stdout)
	e.Stderr = clipLogText(e.Stderr)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf(L("创建日志目录失败：%w"), err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	a.logMu.Lock()
	defer a.logMu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_ = f.Chmod(0o600)
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// AppendExecLog appends one finished run when execution logging is enabled.
// It is a no-op by default, so commands never leave traces unless the user
// explicitly turns logging on in settings.
func (a *App) AppendExecLog(e ExecLogEntry) error {
	settings := a.store.Settings()
	if !settings.LogEnabled {
		return nil
	}
	path, err := a.ExecLogFilePath(e, settings)
	if err != nil {
		return err
	}
	return a.appendLogEntry(path, e)
}

// AppendTaskLog writes one host record to the success or failure orchestration
// log. It is independent from terminal execution logging.
func (a *App) AppendTaskLog(e ExecLogEntry, success bool) error {
	settings := a.store.Settings()
	if !settings.TaskLogEnabled {
		return nil
	}
	path, err := a.TaskLogFilePath(e, settings, success)
	if err != nil {
		return err
	}
	return a.appendLogEntry(path, e)
}
