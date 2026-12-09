package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildUploadPlanRejectsSameRemoteTarget(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "a", "config.yml")
	b := filepath.Join(base, "b", "config.yml")
	for _, p := range []string{a, b} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := buildUploadPlan([]string{a, b}, "/tmp/work")
	if err == nil || !strings.Contains(err.Error(), "config.yml") {
		t.Fatalf("expected a conflict error naming the file, got %v", err)
	}
}

func TestBuildUploadPlanKeepsDistinctNames(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "a.yml")
	b := filepath.Join(base, "dir")
	if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(b, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "sub", "c.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := buildUploadPlan([]string{a, b}, "/tmp/work")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].Remote != "/tmp/work/a.yml" || plan[1].Remote != "/tmp/work/dir/sub/c.txt" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}
