package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestTaskResultsCSV(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "token value"); err != nil {
		t.Fatal(err)
	}
	h := saveHost(t, d.app, HostInput{Name: "web-1", Address: "10.0.0.1", Port: 22, Username: "root", Group: "web", AuthMode: AuthAuto})
	d.reloadHosts()
	d.taskRunID = "task-20261122-210000-abc"
	d.taskOrder = []string{h.ID}
	d.taskHosts = map[string]*taskHostState{
		h.ID: {
			ID: h.ID, Status: "done", Phase: "完成", Output: "ok, token value\nsecond line",
			StdErr: "warn token value", Err: "", ArtifactErr: "", ExitCode: 0,
			DurationMs: 120, StartedAt: time.Date(2026, 11, 22, 21, 0, 0, 0, time.Local),
			Artifacts: 2,
		},
	}
	task := TaskConfig{Name: "巡检, 任务"}
	flow := OrchestrationConfig{Name: "巡检包"}
	data, err := d.taskResultsCSV(task, flow)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("\ufeff")) {
		t.Fatal("CSV is missing the UTF-8 BOM")
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(rows[0]) != 16 || len(rows[1]) != 16 {
		t.Fatalf("CSV shape = %d rows, header=%d, first=%d", len(rows), len(rows[0]), len(rows[1]))
	}
	if rows[1][0] != "巡检, 任务" || rows[1][3] != "web-1" || rows[1][6] != "成功" || rows[1][8] != "0" {
		t.Fatalf("CSV row = %#v", rows[1])
	}
	for _, field := range rows[1] {
		if strings.Contains(field, "token value") {
			t.Fatalf("secret leaked in CSV: %#v", rows[1])
		}
	}
	if !strings.Contains(rows[1][14], "***") || !strings.Contains(rows[1][15], "***") {
		t.Fatalf("stdout/stderr were not redacted: %#v", rows[1])
	}
	if got := taskCSVFileName("巡检任务", "task-20261122-210000-abc"); got != "巡检任务-task-20261122-210000-abc.csv" {
		t.Fatalf("CSV name = %q", got)
	}
}

func TestExportTaskResultsWritesFile(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "export-host", Address: "10.0.0.2", Port: 22, Username: "root", AuthMode: AuthAuto})
	d.reloadHosts()
	d.taskOrder = []string{h.ID}
	d.taskHosts = map[string]*taskHostState{
		h.ID: {ID: h.ID, Status: "done", Phase: "完成", Output: "ok", ExitCode: 0},
	}
	d.taskDraft.Name = "导出任务"
	d.taskRunID = "task-export-test"
	path := filepath.Join(t.TempDir(), "results.csv")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := mygoDialogSaveTaskCSV
	mygoDialogSaveTaskCSV = func(opts mygo.SaveDialogOptions) (string, error) { return path, nil }
	defer func() { mygoDialogSaveTaskCSV = old }()

	d.exportTaskResultsCSV()
	deadline := time.Now().Add(2 * time.Second)
	var info os.FileInfo
	for {
		var err error
		info, err = os.Stat(path)
		if err == nil && info.Mode().Perm() == 0o600 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("exported CSV was not written with mode 0600: %v %v", info, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("export-host")) {
		t.Fatalf("CSV does not contain host row: %q", data)
	}
}
