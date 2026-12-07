package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecLogOffByDefault(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(t.TempDir(), "logs")
	s := app.store.Settings()
	s.LogDir, s.LogFileName = logDir, "${date}-${host}.log"
	if err := app.store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := app.AppendExecLog(ExecLogEntry{HostName: "alpha", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(logDir); !os.IsNotExist(err) {
		t.Fatalf("logging off still created %s: %v", logDir, err)
	}
}

func TestExecLogVariableFileName(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logDir := t.TempDir()
	s := app.store.Settings()
	s.LogEnabled = true
	s.LogDir = logDir
	s.LogFileName = "${date}-${host}.log"
	if err := app.store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 20, 10, 30, 0, 0, time.Local)
	e1 := ExecLogEntry{ID: "one", RunID: "run-1", Kind: "single", RunAs: ExecAsUser, HostName: "alpha", Command: "true", Status: "exit", StartedAt: day}
	e2 := ExecLogEntry{ID: "two", RunID: "run-2", Kind: "single", RunAs: ExecAsRoot, HostName: "beta", Command: "false", Status: "exit", ExitCode: 1, StartedAt: day}
	for _, e := range []ExecLogEntry{e1, e2} {
		if err := app.AppendExecLog(e); err != nil {
			t.Fatal(err)
		}
	}
	alpha := filepath.Join(logDir, "2026-11-20-alpha.log")
	beta := filepath.Join(logDir, "2026-11-20-beta.log")
	for _, path := range []string{alpha, beta} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("execution log is readable by others: %o", info.Mode().Perm())
		}
	}
	body, err := os.ReadFile(alpha)
	if err != nil {
		t.Fatal(err)
	}
	var got ExecLogEntry
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(body))), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "one" || got.HostName != "alpha" || got.RunAs != ExecAsUser {
		t.Fatalf("unexpected entry: %+v", got)
	}
}

func TestTaskLogIsIndependentFromTerminalLog(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	successDir := filepath.Join(t.TempDir(), "success")
	failureDir := filepath.Join(t.TempDir(), "failure")
	terminalDir := filepath.Join(t.TempDir(), "terminal")
	s := app.store.Settings()
	s.LogEnabled = false
	s.LogDir = terminalDir
	s.LogFileName = "terminal-${date}.log"
	s.TaskLogEnabled = true
	s.TaskLogSuccessDir = successDir
	s.TaskLogSuccessName = "success-${task}-${date}.log"
	s.TaskLogFailureDir = failureDir
	s.TaskLogFailureName = "failure-${date}.log"
	if err := app.store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 22, 9, 0, 0, 0, time.Local)
	okEntry := ExecLogEntry{
		ID: "ok", RunID: "run-ok", Kind: "task", FlowID: "flow_1",
		FlowName: "发布/预发", TaskID: "task_1", TaskName: "发布/预发",
		HostName: "web-1", HostIP: "10.0.0.1", Port: 22,
		Status: "done", ExecStarted: true, ExitCode: 1,
		Stdout: "all good\n", Stderr: "script warning\n", StartedAt: day,
	}
	if err := app.AppendTaskLog(okEntry, true); err != nil {
		t.Fatal(err)
	}
	failEntry := okEntry
	failEntry.ID = "fail"
	failEntry.RunID = "run-fail"
	failEntry.ExecStarted = false
	failEntry.ExitCode = 0
	failEntry.Stdout = ""
	failEntry.Stderr = ""
	failEntry.Error = "密码错误"
	if err := app.AppendTaskLog(failEntry, false); err != nil {
		t.Fatal(err)
	}
	if err := app.AppendExecLog(ExecLogEntry{ID: "terminal", Kind: "single", StartedAt: day}); err != nil {
		t.Fatal(err)
	}

	successPath := filepath.Join(successDir, "success-发布_预发-2026-11-22.log")
	failurePath := filepath.Join(failureDir, "failure-2026-11-22.log")
	successBody, err := os.ReadFile(successPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"flowName":"发布/预发"`, `"taskId":"task_1"`, `"taskName":"发布/预发"`, `"hostIp":"10.0.0.1"`, `"stdout":"all good\n"`, `"stderr":"script warning\n"`, `"status":"done"`} {
		if !strings.Contains(string(successBody), want) {
			t.Fatalf("success log missing %s: %s", want, successBody)
		}
	}
	failureBody, err := os.ReadFile(failurePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(failureBody), `"error":"密码错误"`) || strings.Contains(string(failureBody), `"stdout"`) {
		t.Fatalf("failure log = %s", failureBody)
	}
	if _, err := os.Stat(terminalDir); !os.IsNotExist(err) {
		t.Fatalf("terminal logging off still created %s: %v", terminalDir, err)
	}
	for _, path := range []string{successPath, failurePath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("orchestration log is readable by others: %o", info.Mode().Perm())
		}
	}
}

func TestTaskLogTemplateUsesTaskIdentity(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logDir := t.TempDir()
	s := app.store.Settings()
	s.TaskLogEnabled = true
	s.TaskLogSuccessDir = logDir
	s.TaskLogSuccessName = "task-${task}-${taskid}-${date}.log"
	s.TaskLogFailureName = "task-failure-${date}.log"
	if err := app.store.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 22, 10, 0, 0, 0, time.Local)
	entry := ExecLogEntry{
		ID: "task-entry", Kind: "task", FlowID: "flow_1", FlowName: "发布包",
		TaskID: "task_1", TaskName: "发布/生产", HostIP: "10.0.0.1", Status: "done",
		ExecStarted: true, StartedAt: day,
	}
	if err := app.AppendTaskLog(entry, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(logDir, "task-发布_生产-task_1-2026-11-22.log")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("task log path %s: %v", path, err)
	}
	for _, want := range []string{`"taskId":"task_1"`, `"taskName":"发布/生产"`, `"flowName":"发布包"`, `"hostIp":"10.0.0.1"`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("task log missing %s: %s", want, body)
		}
	}
}
