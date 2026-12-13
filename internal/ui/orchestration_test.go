package ui

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFlowConcurrency(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 32}, {-1, 32}, {1, 2}, {2, 2}, {8, 8}, {32, 32}, {128, 128}, {129, 128}, {1000, 128},
	}
	for _, c := range cases {
		if got := taskConcurrency(c.in); got != c.want {
			t.Errorf("taskConcurrency(%d)=%d, want %d", c.in, got, c.want)
		}
	}
}

func TestTaskTargetsAndPersistence(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, in := range []HostInput{
		{Name: "web-1", Address: "10.0.0.1", Port: 22, Username: "root", Group: "web", AuthMode: AuthAuto},
		{Name: "web-2", Address: "10.0.0.2", Port: 22, Username: "root", Group: "web", AuthMode: AuthAuto},
		{Name: "db-1", Address: "10.0.0.3", Port: 22, Username: "root", Group: "db", AuthMode: AuthAuto},
		{Name: "single", Address: "10.0.0.4", Port: 22, Username: "root", AuthMode: AuthAuto},
	} {
		saveHost(t, d.app, in)
	}
	d.reloadHosts()

	flow := OrchestrationConfig{
		ID: newOrchestrationID(), Name: "巡检", ScriptType: FlowShell, Script: "echo ok",
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := d.app.Store.UpsertOrchestration(flow); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()

	var singleID string
	for _, h := range d.hosts {
		if h.Name == "single" {
			singleID = h.ID
		}
	}
	task := TaskConfig{Name: "巡检任务", FlowID: flow.ID, Groups: []string{"web"}}
	if got := len(d.taskTargets(task)); got != 2 {
		t.Fatalf("group targets = %d, want 2", got)
	}
	task.HostIDs = []string{singleID}
	if got := len(d.taskTargets(task)); got != 3 {
		t.Fatalf("union targets = %d, want 3 (2 group + 1 single)", got)
	}
	task.IncludeUngrouped = true
	if got := len(d.taskTargets(task)); got != 3 {
		t.Fatalf("ungrouped union = %d, want 3 (individual host is also ungrouped)", got)
	}
	task.ID = newTaskID()
	task.CreatedAt, task.UpdatedAt = time.Now(), time.Now()
	if err := d.app.Store.UpsertTask(task); err != nil {
		t.Fatal(err)
	}
	d.reloadTasks()
	if len(d.tasks) != 1 || len(d.tasks[0].Groups) != 1 || d.tasks[0].FlowID != flow.ID {
		t.Fatalf("persisted tasks = %+v", d.tasks)
	}
	d.reloadFlows()
	if len(d.flows) != 1 || d.flows[0].ID != flow.ID {
		t.Fatalf("orchestration = %+v", d.flows)
	}
}

func TestFlowRunOverSSHWithFilesAndZip(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{
		Name: "flow-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthAuto,
	})
	d.reloadHosts()

	inputDir := t.TempDir()
	input := filepath.Join(inputDir, "input.txt")
	if err := os.WriteFile(input, []byte("from-local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	remoteBase := filepath.Join(t.TempDir(), "remote")
	script := `set -eu
mkdir -p out
cat input.txt > out/copied.txt
printf 'from-remote\n' > out/result.txt
printf 'work=%s\n' "$FLETRA_WORKDIR"
`
	d.newFlow()
	d.flowArtifactText = "out"
	d.flowDraft.Name = "端到端编排"
	d.flowDraft.InputFiles = []string{input}
	d.flowDraft.RemoteDir = remoteBase
	d.flowDraft.Script = script
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "端到端任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()

	done := d.taskDoneCh
	if done == nil {
		t.Fatal("flow completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	if len(d.taskOrder) != 1 {
		t.Fatalf("flow order = %+v", d.taskOrder)
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 || bs.Artifacts == 0 {
		t.Fatalf("flow host state = %+v", bs)
	}
	if !strings.Contains(bs.Output, "from-remote") && !strings.Contains(bs.Output, "work=") {
		t.Fatalf("stdout = %q", bs.Output)
	}
	if !taskResultExists(d.taskResult) {
		t.Fatalf("result zip missing: %q", d.taskResult)
	}
	zr, err := zip.OpenReader(d.taskResult)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for name := range names {
		if strings.HasSuffix(name, "/stdout.log") || strings.HasSuffix(name, "/stderr.log") {
			t.Fatalf("result zip should not contain terminal logs: %v", names)
		}
	}
	foundArtifact := false
	for name := range names {
		if strings.Contains(name, "out/result.txt") {
			foundArtifact = true
		}
	}
	if !foundArtifact {
		t.Fatalf("artifact missing from zip: %v", names)
	}
	if bs.WorkDir == "" {
		t.Fatal("remote work directory was not recorded")
	}
	if _, err := os.Stat(bs.WorkDir); !os.IsNotExist(err) {
		t.Fatalf("remote work directory was not cleaned: %q err=%v", bs.WorkDir, err)
	}
}

func TestFlowRunRootThroughSu(t *testing.T) {
	srv := startTestSSH(t, "pw")
	srv.installSu("rootpw")
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "su-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true,
		RootPassword: "rootpw", RootPasswordChanged: true,
		AuthMode: AuthPassword,
	})
	d.reloadHosts()

	d.newFlow()
	d.flowDraft.Name = "root su 编排"
	d.flowDraft.RunAs = ExecAsRoot
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowArtifactText = "out"
	d.flowDraft.Script = `set -eu
mkdir -p out
printf 'su-result
' > out/result.txt
printf 'user=%s
' "$(id -un)"
`
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "root su 任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("flow completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 || bs.Artifacts == 0 {
		t.Fatalf("su flow host state = %+v", bs)
	}
	if !strings.Contains(bs.StdErr+bs.Output, "Password:") {
		t.Fatalf("su prompt missing from output: stdout=%q stderr=%q", bs.Output, bs.StdErr)
	}
	if !taskResultExists(d.taskResult) {
		t.Fatalf("result missing: %q", d.taskResult)
	}
}

func TestFlowCommandAndArtifactPath(t *testing.T) {
	cmd := flowRunCommand(FlowShell, "/tmp/a b", "run-1", OrchestrationConfig{ID: "f1", Name: "巡检", ScriptType: FlowShell}, TaskConfig{ID: "t1", Name: "巡检任务"}, HostSummary{ID: "h1", Name: "web"}, "_fletra_orchestrate.sh")
	if !strings.Contains(cmd, "cd '/tmp/a b'") || !strings.Contains(cmd, "FLETRA_RUN_ID='run-1'") || !strings.Contains(cmd, "FLETRA_TASK_ID='t1'") {
		t.Fatalf("shell command = %s", cmd)
	}
	if !strings.Contains(cmd, "MYSSH_RUN_ID='run-1'") || !strings.Contains(cmd, "MYSSH_TASK_ID='t1'") {
		t.Fatalf("legacy environment aliases missing: %s", cmd)
	}
	cmd = flowRunCommand(FlowPython, "/tmp/work", "run-2", OrchestrationConfig{ID: "f2", Name: "py", ScriptType: FlowPython}, TaskConfig{ID: "t2", Name: "py 任务"}, HostSummary{ID: "h2", Name: "db"}, "_fletra_orchestrate.py")
	if !strings.Contains(cmd, "python3 ./_fletra_orchestrate.py") {
		t.Fatalf("python command = %s", cmd)
	}
	remote, local, err := flowArtifactPath("/home/u", "/tmp/work", "out/result.txt")
	if err != nil || remote != "/tmp/work/out/result.txt" || local != "out/result.txt" {
		t.Fatalf("artifact = %q %q %v", remote, local, err)
	}
	remote, local, err = flowArtifactPath("/home/u", "/tmp/work", "/var/log/app.log")
	if err != nil || remote != "/var/log/app.log" || local != "root/var/log/app.log" {
		t.Fatalf("absolute artifact = %q %q %v", remote, local, err)
	}
	for _, raw := range []string{"../outside", "../../config.json", "..\\windows", "./../outside"} {
		if _, _, err := flowArtifactPath("/home/u", "/tmp/work", raw); err == nil {
			t.Fatalf("artifact traversal %q was accepted", raw)
		}
	}
}

func TestFlowZipDirectory(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "host", "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "host", "out", "result.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "result.zip")
	if err := zipDirectory(src, dst); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 1 || !strings.Contains(zr.File[0].Name, "result.txt") {
		t.Fatalf("zip entries = %+v", zr.File)
	}
	_ = fmt.Sprintf("%v", zr.File)
}

// taskSnapshot copies task UI state under the windowless update lock. Tests
// that poll a running task must not read taskHosts fields directly: worker
// callbacks update them through d.update.
func taskSnapshot(d *desk, hostID string) (running bool, state taskHostState, ok bool) {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	running = d.taskRunning
	bs := d.taskHosts[hostID]
	if bs == nil {
		return running, taskHostState{}, false
	}
	return running, *bs, true
}

func TestFlowRunPythonOverSSH(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{Name: "py-host", Address: "127.0.0.1", Port: srv.port(), Username: "tester", AuthMode: AuthAuto})
	d.reloadHosts()
	d.newFlow()
	d.flowDraft.Name = "Python 编排"
	d.flowDraft.ScriptType = FlowPython
	d.flowDraft.Script = `import os, socket
os.makedirs("out", exist_ok=True)
open("out/py.txt", "w").write(socket.gethostname() + "\n")
print("python-ok", os.getenv("FLETRA_RUN_ID")[:5])
`
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowArtifactText = "out"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "Python 任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	deadline := time.Now().Add(30 * time.Second)
	for {
		running, _, _ := taskSnapshot(d, h.ID)
		if !running || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	_, bs, ok := taskSnapshot(d, h.ID)
	if !ok || bs.Status != "done" || bs.ExitCode != 0 {
		t.Fatalf("python flow state = %+v", bs)
	}
	if !strings.Contains(bs.Output, "python-ok") {
		t.Fatalf("python output = %q", bs.Output)
	}
}

// A script with "#!/bin/bash" runs under bash, so bash-only syntax works on
// hosts where sh is dash.
func TestFlowShellHonorsShebangOverSSH(t *testing.T) {
	base := t.TempDir()
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "bash-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true, AuthMode: AuthPassword,
	})
	d.reloadHosts()
	d.newFlow()
	d.flowDraft.Name = "bash only"
	d.flowDraft.RemoteDir = filepath.Join(base, "remote")
	d.flowDraft.Script = "#!/bin/bash\nif [[ -n \"$FLETRA_HOST_NAME\" ]]; then echo bash-ok; else exit 1; fi\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	select {
	case <-d.taskDoneCh:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" {
		t.Fatalf("host state = %+v", bs)
	}
	if !strings.Contains(bs.Output, "bash-ok") {
		t.Fatalf("stdout = %q, stderr = %q", bs.Output, bs.StdErr)
	}
}

func TestFlowRunWithoutArtifactsProducesNoResult(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{
		Name: "run-only", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthAuto,
	})
	d.reloadHosts()

	d.newFlow()
	d.flowDraft.Name = "只执行编排"
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowDraft.Script = "set -eu\nmkdir -p out\nprintf 'not collected\\n' > out/skip.txt\nprintf 'run-only-ok\\n'\n"
	d.flowArtifactText = ""
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "只执行任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()

	done := d.taskDoneCh
	if done == nil {
		t.Fatal("flow completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 {
		t.Fatalf("flow host state = %+v", bs)
	}
	if bs.Artifacts != 0 {
		t.Fatalf("run-only flow collected %d artifacts", bs.Artifacts)
	}
	if d.taskResult != "" || d.taskDraft.LastResult != "" {
		t.Fatalf("run-only task produced a result: current=%q last=%q", d.taskResult, d.taskDraft.LastResult)
	}
	results := filepath.Join(d.taskRunDir(d.taskRunID), "results")
	if _, err := os.Stat(results); !os.IsNotExist(err) {
		t.Fatalf("run-only flow created a results directory: %q err=%v", results, err)
	}
}

func TestFlowResultSingleFilePassThrough(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	runID := "task-20261122-120000-test"
	srcDir := filepath.Join(d.taskRunDir(runID), "results", "host", "dist")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(srcDir, "app.zip")
	if err := os.WriteFile(result, []byte("already-packed"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := d.packageTaskResults(runID, TaskConfig{Name: "单结果"})
	if err != nil {
		t.Fatal(err)
	}
	if got != result {
		t.Fatalf("single result = %q, want %q", got, result)
	}
	if _, err := os.Stat(filepath.Join(d.taskRunDir(runID), "单结果-"+runID+".zip")); !os.IsNotExist(err) {
		t.Fatalf("single result was wrapped in a second zip: %v", err)
	}
}

func TestFlowPackageWithoutFilesFails(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if _, err := d.packageTaskResults("task-empty", TaskConfig{Name: "空结果"}); err == nil {
		t.Fatal("empty result collection should fail")
	}
}

func TestLogFlowHostRoutesSuccessAndFailure(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	successDir := filepath.Join(t.TempDir(), "success")
	failureDir := filepath.Join(t.TempDir(), "failure")
	d.settings.TaskLogEnabled = true
	d.settings.TaskLogSuccessDir = successDir
	d.settings.TaskLogSuccessName = "success-${task}-${date}.log"
	d.settings.TaskLogFailureDir = failureDir
	d.settings.TaskLogFailureName = "failure-${date}.log"
	if !d.saveSettings(true) {
		t.Fatalf("save settings: %s", d.settingsErr)
	}
	o := OrchestrationConfig{ID: "flow_1", Name: "发布/预发", ScriptType: FlowShell}
	task := TaskConfig{ID: "task_1", Name: "发布任务", FlowID: o.ID}
	h := HostSummary{ID: "h_1", Name: "web-1", Address: "10.0.0.1", Username: "root", Group: "web"}
	start := time.Date(2026, 11, 22, 10, 0, 0, 0, time.Local)
	d.logTaskHost(o, task, "run-ok", h, &taskHostState{
		Status: "done", ExitCode: 1, ExecStarted: true,
		Output: "stdout-ok\n", StdErr: "stderr-warn\n", ArtifactErr: "结果缺失",
		WorkDir: "/tmp/work",
	}, start, ExecAsUser)
	d.logTaskHost(o, task, "run-bad", h, &taskHostState{
		Status: "error", ExecStarted: false, Err: "密码错误",
		WorkDir: "/tmp/never-created",
	}, start, ExecAsUser)
	successPath := filepath.Join(successDir, "success-发布任务-2026-11-22.log")
	failurePath := filepath.Join(failureDir, "failure-2026-11-22.log")
	for _, path := range []string{successPath, failurePath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing routed log %s: %v", path, err)
		}
	}
	successBody, err := os.ReadFile(successPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"hostIp":"10.0.0.1"`, `"stdout":"stdout-ok\n"`, `"stderr":"stderr-warn\n"`, `"exitCode":1`, `"execStarted":true`} {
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
}

func TestFlowScriptErrorStillWritesSuccessLog(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	defaultCred := saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{
		Name: "script-error", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthAuto,
	})
	d.reloadHosts()
	successDir := filepath.Join(t.TempDir(), "success")
	failureDir := filepath.Join(t.TempDir(), "failure")
	d.settings.TaskLogEnabled = true
	d.settings.TaskLogSuccessDir = successDir
	d.settings.TaskLogSuccessName = "success.log"
	d.settings.TaskLogFailureDir = failureDir
	d.settings.TaskLogFailureName = "failure.log"
	d.settings.DefaultCredentialID = defaultCred.ID
	if !d.saveSettings(true) {
		t.Fatalf("save settings: %s", d.settingsErr)
	}

	d.newFlow()
	d.flowDraft.Name = "脚本报错"
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowDraft.Script = "set -eu\nprintf 'stdout-ok\\n'\nprintf 'stderr-warn\\n' >&2\nexit 7\n"
	d.flowArtifactText = ""
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "脚本报错任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	seenDone := d.taskDoneCh
	select {
	case <-seenDone:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	successPath := filepath.Join(successDir, "success.log")
	body, err := os.ReadFile(successPath)
	if err != nil {
		t.Fatalf("script error should be in success log: %v", err)
	}
	for _, want := range []string{`"hostIp":"127.0.0.1"`, `stdout-ok`, `stderr-warn`, `"exitCode":7`, `"execStarted":true`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("success log missing %s: %s", want, body)
		}
	}
	if _, err := os.Stat(filepath.Join(failureDir, "failure.log")); !os.IsNotExist(err) {
		t.Fatalf("script exit must not write failure log: %v", err)
	}
}

func TestFlowRootStageKeepsChownInsideWork(t *testing.T) {
	base := t.TempDir()
	srv := startTestSSH(t, "pw")
	srv.suLog = filepath.Join(base, "su.log")
	srv.installSu("rootpw")
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "stage-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true,
		RootPassword: "rootpw", RootPasswordChanged: true,
		AuthMode: AuthPassword,
	})
	d.reloadHosts()

	outside := filepath.Join(base, "outside-report.txt")
	if err := os.WriteFile(outside, []byte("report from outside work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.newFlow()
	d.flowDraft.Name = "root staging"
	d.flowDraft.RunAs = ExecAsRoot
	d.flowDraft.RemoteDir = filepath.Join(base, "remote")
	d.flowArtifactText = outside
	d.flowDraft.Script = "printf 'stage script\\n'\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "root staging task"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("flow completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" || bs.Artifacts == 0 {
		t.Fatalf("host state = %+v", bs)
	}
	if !taskResultExists(d.taskResult) {
		t.Fatalf("result missing: %q", d.taskResult)
	}
	log, err := os.ReadFile(srv.suLog)
	if err != nil {
		t.Fatal(err)
	}
	work := bs.WorkDir
	if work == "" {
		t.Fatal("work dir missing")
	}
	var chowns, copies []string
	for _, line := range strings.Split(string(log), "\n") {
		if strings.HasPrefix(line, "chown ") {
			chowns = append(chowns, line)
		}
		if strings.Contains(line, "cp -a --") {
			copies = append(copies, line)
		}
	}
	if len(chowns) == 0 {
		t.Fatal("no chown command was run")
	}
	for _, line := range chowns {
		if !strings.Contains(line, shellQuote(work)) {
			t.Fatalf("chown touched a path outside work: %q (work=%q)", line, work)
		}
	}
	if len(copies) == 0 {
		t.Fatal("outside result was not staged into work")
	}
}

func TestFlowUsesEncryptedVariableEnvironment(t *testing.T) {
	base := t.TempDir()
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "token value"); err != nil {
		t.Fatal(err)
	}
	h := saveHost(t, d.app, HostInput{
		Name: "secret-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true,
		AuthMode: AuthPassword,
	})
	d.reloadHosts()

	d.newFlow()
	d.flowDraft.Name = "secret env"
	d.flowDraft.RemoteDir = filepath.Join(base, "remote")
	d.flowArtifactText = "out.txt"
	d.flowDraft.Script = `set -eu
if [ "$FLETRA_SECRET_DEPLOY_TOKEN" = "token value" ]; then
  printf 'secret-env-ok\n' > out.txt
else
  printf 'secret-env-missing\n' > out.txt
fi
`
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "secret env task"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("flow completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 {
		t.Fatalf("host state = %+v", bs)
	}
	if !taskResultExists(d.taskResult) {
		t.Fatalf("result missing: %q", d.taskResult)
	}
}

// A script may leave a symlink in its work directory (for example
// `ln -s /var/log/app ./logs`). Cleanup must remove the link only.
func TestFlowCleanupDoesNotFollowSymlinkOutOfWork(t *testing.T) {
	base := t.TempDir()
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "link-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true, AuthMode: AuthPassword,
	})
	d.reloadHosts()
	keep := filepath.Join(base, "precious")
	if err := os.MkdirAll(keep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keep, "data.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.newFlow()
	d.flowDraft.Name = "leaves a symlink"
	d.flowDraft.RemoteDir = filepath.Join(base, "remote")
	d.flowArtifactText = "."
	d.flowDraft.Script = "ln -s " + shellQuote(keep) + " ./logs\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "symlink task"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	select {
	case <-d.taskDoneCh:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" {
		t.Fatalf("host state = %+v", bs)
	}
	if _, err := os.Stat(filepath.Join(keep, "data.txt")); err != nil {
		t.Fatalf("cleanup followed a symlink and deleted files outside the work directory: %v", err)
	}
}

func TestFlowWorkDirectoryIsPrivate(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "perm-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", Password: "pw", PasswordChanged: true, AuthMode: AuthPassword,
	})
	d.reloadHosts()
	base := t.TempDir()
	modeFile := filepath.Join(base, "mode.txt")
	d.newFlow()
	d.flowDraft.Name = "private work dir"
	d.flowDraft.RemoteDir = filepath.Join(base, "remote")
	// The work directory is deleted when the run ends, so the script records
	// its own permissions in a file outside the directory.
	d.flowDraft.Script = "stat -c %a \"$FLETRA_WORKDIR\" > " + shellQuote(modeFile) + "\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	select {
	case <-d.taskDoneCh:
	case <-time.After(30 * time.Second):
		t.Fatal("flow did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "done" {
		t.Fatalf("host state = %+v", bs)
	}
	mode, err := os.ReadFile(modeFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(mode)) != "700" {
		t.Fatalf("work directory mode = %q, want 700", strings.TrimSpace(string(mode)))
	}
}

// Result folders are named after the address, so two hosts that both show
// "web" in the sidebar never share one.
func TestFlowHostFoldersLeadWithAddress(t *testing.T) {
	m := flowHostFolders([]HostSummary{
		{ID: "1", Name: "web", Address: "10.0.0.1"},
		{ID: "2", Name: "web", Address: "10.0.0.2"},
	})
	if m["1"] != "10.0.0.1-web" || m["2"] != "10.0.0.2-web" {
		t.Fatalf("folders = %v", m)
	}
	m = flowHostFolders([]HostSummary{{ID: "3", Name: "web"}})
	if m["3"] != "web" {
		t.Fatalf("host without an address = %q, want its name", m["3"])
	}
}

// Even a full address+name clash (same box saved twice on different ports)
// must not give two hosts the same folder.
func TestFlowHostFoldersAvoidSecondRoundCollisions(t *testing.T) {
	m := flowHostFolders([]HostSummary{
		{ID: "1", Name: "db", Address: "10.0.0.9"},
		{ID: "2", Name: "db", Address: "10.0.0.9"},
		{ID: "3", Name: "db-2", Address: "10.0.0.9"},
		{ID: "4", Name: "db-2", Address: "10.0.0.9"},
	})
	seen := map[string]bool{}
	for id, folder := range m {
		if folder == "" {
			t.Fatalf("host %s has no folder", id)
		}
		if seen[folder] {
			t.Fatalf("folder %q used twice: %v", folder, m)
		}
		seen[folder] = true
	}
}

func TestFlowShellRunsTheShebangInterpreter(t *testing.T) {
	cases := []struct{ script, want string }{
		{"#!/bin/bash\necho ok\n", "/bin/bash"},
		{"#!/usr/bin/env bash\necho ok\n", "bash"},
		{"#!/usr/bin/env -S bash -e\necho ok\n", "bash"},
		{"#!/bin/sh\necho ok\n", "/bin/sh"},
		{"#!/bin/bash\r\necho ok\r\n", "/bin/bash"},
		{"echo ok\n", "sh"},
		{"\n#!/bin/bash\necho ok\n", "sh"},
		{"#!/usr/bin/env\n", "sh"},
	}
	for _, c := range cases {
		flow := OrchestrationConfig{Script: c.script}
		cmd := flowRunCommand(FlowShell, "/tmp/work", "run-1", flow, TaskConfig{}, HostSummary{}, "_fletra_orchestrate.sh")
		if !strings.HasSuffix(cmd, shellQuote(c.want)+" ./_fletra_orchestrate.sh") {
			t.Errorf("script %q ran with %q, want %q", c.script, cmd, c.want)
		}
	}
}
