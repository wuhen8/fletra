package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTaskRetryAllFailedHosts(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	var hosts []HostSummary
	for i := 1; i <= 2; i++ {
		h := saveHost(t, d.app, HostInput{
			Name: fmt.Sprintf("retry-%d", i), Address: "127.0.0.1", Port: srv.port(),
			Username: "tester", AuthMode: AuthAuto,
		})
		hosts = append(hosts, h)
	}
	d.reloadHosts()

	marks := filepath.Join(t.TempDir(), "marks")
	if err := os.MkdirAll(marks, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`m="%s/$FLETRA_HOST_NAME"; if [ -f "$m" ]; then echo retried; exit 0; fi; touch "$m"; echo first-run; exit 7`, marks)
	d.newFlow()
	d.flowDraft.Name = "重试编排"
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowDraft.Script = script
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "重试任务"
	d.taskDraft.HostIDs = []string{hosts[0].ID, hosts[1].ID}
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("task completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("first run did not finish")
	}
	if d.taskDone != 2 {
		t.Fatalf("taskDone after first run = %d", d.taskDone)
	}
	for _, h := range hosts {
		bs := d.taskHosts[h.ID]
		if bs == nil || bs.Status != "done" || bs.ExitCode != 7 || bs.ArtifactErr != "" {
			t.Fatalf("first run host %s = %+v", h.Name, bs)
		}
	}
	// The shell command fails on the first invocation and succeeds on the
	// second, so retrying all failed hosts exercises the real failure path.
	d.retryFailedTaskHosts()
	done = d.taskDoneCh
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("retry did not finish")
	}
	if d.taskDone != 2 {
		t.Fatalf("taskDone after retry = %d", d.taskDone)
	}
	for _, h := range hosts {
		bs := d.taskHosts[h.ID]
		if bs == nil || bs.Status != "done" || bs.ExitCode != 0 {
			t.Fatalf("retry host %s = %+v", h.Name, bs)
		}
	}
}

func TestTaskStopSingleHost(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	h := saveHost(t, d.app, HostInput{
		Name: "stop-1", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthAuto,
	})
	d.reloadHosts()
	d.newFlow()
	d.flowDraft.Name = "停止编排"
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowDraft.Script = "echo started\nsleep 2\n"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "停止任务"
	d.taskDraft.HostIDs = []string{h.ID}
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("task completion channel missing")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, bs, ok := taskSnapshot(d, h.ID)
		if ok && bs.Status == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("host never reached running: %+v", bs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.stopTaskHost(h.ID)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("stop did not finish")
	}
	bs := d.taskHosts[h.ID]
	if bs == nil || bs.Status != "stopped" || taskHostFailed(bs) {
		t.Fatalf("stopped host state = %+v failed=%v", bs, taskHostFailed(bs))
	}
	if d.taskDone != 1 || d.taskTotal != 1 {
		t.Fatalf("progress = %d/%d", d.taskDone, d.taskTotal)
	}
	if key, _ := d.taskRunState(d.taskDraft); key != "stopped" {
		t.Fatalf("task state = %q, want stopped", key)
	}
}
