package ui

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestTaskRunAutoTrustsUnknownHostKey(t *testing.T) {
	srv := startTestSSH(t, "pw")
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, d.app, HostInput{
		Name: "fresh-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthAuto,
	})
	d.reloadHosts()
	addr := hostAddress(HostConfig{Address: "127.0.0.1", Port: srv.port(), Protocol: ProtocolSSH})
	if known := d.app.Store.KnownHost(addr); known != "" {
		t.Fatalf("test host already has a pinned key: %q", known)
	}

	d.newFlow()
	d.flowDraft.Name = "自动信任指纹"
	d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), "remote")
	d.flowDraft.Script = "echo ok"
	if !d.saveFlowDraft(true) {
		t.Fatal("save flow failed")
	}
	d.newTaskForFlow(d.flowDraft.ID)
	d.taskDraft.Name = "自动信任任务"
	d.taskDraft.HostIDs = []string{host.ID}

	var prompts atomic.Int32
	d.app.Hub.SetHostKeyPrompt(func(context.Context, string, string, string) (HostKeyDecision, error) {
		prompts.Add(1)
		return HostKeyDecisionCancel, nil
	})
	d.startTaskRun()
	done := d.taskDoneCh
	if done == nil {
		t.Fatal("task completion channel missing")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("task did not finish")
	}
	if n := prompts.Load(); n != 0 {
		t.Fatalf("task run opened %d host key prompt(s), want 0", n)
	}
	bs := d.taskHosts[host.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 {
		t.Fatalf("task host state = %+v", bs)
	}
	actual := d.app.Store.KnownHost(addr)
	if actual == "" {
		t.Fatal("task run did not save the auto-confirmed fingerprint")
	}

	// A task run also replaces a stale pinned fingerprint without asking.
	if err := d.app.Store.RememberKnownHost(addr, "SHA256:stale-fingerprint"); err != nil {
		t.Fatal(err)
	}
	d.startTaskRun()
	done = d.taskDoneCh
	if done == nil {
		t.Fatal("task completion channel missing on rerun")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("task rerun did not finish")
	}
	if n := prompts.Load(); n != 0 {
		t.Fatalf("task rerun opened %d host key prompt(s), want 0", n)
	}
	bs = d.taskHosts[host.ID]
	if bs == nil || bs.Status != "done" || bs.ExitCode != 0 {
		t.Fatalf("task rerun host state = %+v", bs)
	}
	if updated := d.app.Store.KnownHost(addr); updated != actual {
		t.Fatalf("task rerun fingerprint = %q, want updated %q", updated, actual)
	}

	// Normal interactive connections must keep rejecting a changed key.
	if err := d.app.Store.RememberKnownHost(addr, "SHA256:stale-fingerprint"); err != nil {
		t.Fatal(err)
	}
	res := NewSessions(d.app).Connect(context.Background(), host.ID)
	if res.Ok || !res.HostKeyChanged {
		t.Fatalf("normal connection should still reject a changed key, got %+v", res)
	}
}
