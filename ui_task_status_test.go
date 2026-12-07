package main

import (
	"strings"
	"testing"
	"time"
)

func TestTaskRunState(t *testing.T) {
	d := &desk{taskRunning: true, taskDone: 1, taskTotal: 3, currentTask: "running-task"}
	if key, label := d.taskRunState(TaskConfig{ID: "running-task"}); key != "running" || !strings.Contains(label, "1/3") {
		t.Fatalf("running task state = %q, %q", key, label)
	}
	if key, _ := d.taskRunState(TaskConfig{ID: "other-task", LastStatus: "success"}); key != "success" {
		t.Fatalf("other task should keep its saved state, got %q", key)
	}

	d.taskStopping = true
	if key, _ := d.taskRunState(TaskConfig{ID: "running-task"}); key != "stopping" {
		t.Fatalf("stopping task state = %q", key)
	}

	d.taskRunning = false
	for _, tc := range []struct {
		status string
		runAt  time.Time
		want   string
	}{
		{"success", time.Now(), "success"},
		{"partial", time.Now(), "partial"},
		{"error", time.Now(), "partial"},
		{"stopped", time.Now(), "stopped"},
		{"", time.Now(), "ran"},
		{"", time.Time{}, "idle"},
	} {
		if key, _ := d.taskRunState(TaskConfig{LastStatus: tc.status, LastRunAt: tc.runAt}); key != tc.want {
			t.Errorf("status %q runAt %v: got %q, want %q", tc.status, tc.runAt, key, tc.want)
		}
	}
}
