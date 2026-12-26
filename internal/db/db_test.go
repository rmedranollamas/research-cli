package db

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/research-cli/internal/config"
)

func resetTestDB(t *testing.T, path string) {
	t.Helper()
	if err := ResetDBForTesting(); err != nil {
		t.Fatal(err)
	}
	oldPath := config.DbPath
	config.DbPath = path
	t.Cleanup(func() {
		if err := ResetDBForTesting(); err != nil {
			t.Errorf("failed to reset history store: %v", err)
		}
		config.DbPath = oldPath
	})
}

func TestTaskLifecycle(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	parentID := "parent-1"
	interactionIDInit := "interaction-init"
	taskID, err := SaveTask(t.Context(), "query", "model", &interactionIDInit, &parentID)
	if err != nil {
		t.Fatal(err)
	}

	report := "report"
	interactionID := "interaction-1"
	if err := UpdateTask(t.Context(), taskID, "COMPLETED", &report, &interactionID); err != nil {
		t.Fatal(err)
	}

	task, err := GetTask(t.Context(), taskID)
	if err != nil {
		t.Fatal(err)
	}
	if task == nil {
		t.Fatal("GetTask returned nil")
	}
	if task.Query != "query" || task.Status != "COMPLETED" || task.Report != report {
		t.Fatalf("GetTask() = %+v", task)
	}

	tasks, err := GetRecentTasks(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != taskID || tasks[0].InteractionID != interactionID {
		t.Fatalf("GetRecentTasks() = %+v", tasks)
	}
}

func TestUpdateTaskWithoutInteractionID(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	taskID, err := SaveTask(t.Context(), "query without interaction", "model-b", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	report := "failed report"
	if err := UpdateTask(t.Context(), taskID, "FAILED", &report, nil); err != nil {
		t.Fatal(err)
	}

	task, err := GetTask(t.Context(), taskID)
	if err != nil {
		t.Fatal(err)
	}
	if task == nil {
		t.Fatal("GetTask returned nil")
	}
	if task.Status != "FAILED" || task.Report != report {
		t.Fatalf("GetTask() = %+v", task)
	}
}

func TestGetTaskNotFound(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	if err := EnsureStore(t.Context()); err != nil {
		t.Fatal(err)
	}

	task, err := GetTask(t.Context(), 999999)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task != nil {
		t.Fatalf("expected nil for non-existent task, got %+v", task)
	}
}

func TestGetRecentTasksLimitsAndOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	for i := 1; i <= 5; i++ {
		q := "query " + string(rune('0'+i))
		if _, err := SaveTask(t.Context(), q, "model", nil, nil); err != nil {
			t.Fatal(err)
		}
	}

	tasks, err := GetRecentTasks(t.Context(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(tasks))
	}
	if tasks[0].ID != 5 || tasks[1].ID != 4 || tasks[2].ID != 3 {
		t.Fatalf("expected newest-first IDs [5 4 3], got [%d %d %d]", tasks[0].ID, tasks[1].ID, tasks[2].ID)
	}

	tasksAll, err := GetRecentTasks(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasksAll) != 5 {
		t.Fatalf("expected 5 tasks, got %d", len(tasksAll))
	}

	tasksZero, err := GetRecentTasks(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasksZero) != 0 {
		t.Fatalf("expected 0 tasks, got %d", len(tasksZero))
	}
}

func TestEnsureStoreCreatesPrivateFile(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "history.json")
	resetTestDB(t, dbPath)

	if err := EnsureStore(t.Context()); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("history file mode = %o, want 0600", got)
	}
}

func TestEnsureStoreExistingDirectoryPermissions(t *testing.T) {
	tmpDir := t.TempDir()
	dbDir := filepath.Join(tmpDir, "existing_dir")
	if err := os.Mkdir(dbDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dbDir, "history.json")
	resetTestDB(t, dbPath)

	if err := EnsureStore(t.Context()); err != nil {
		t.Fatal(err)
	}

	dirInfo, err := os.Stat(dbDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0700 {
		t.Fatalf("dbDir mode = %o, want 0700", got)
	}
}

func TestEnsureStoreRejectsSymlinks(t *testing.T) {
	tmpDir := t.TempDir()
	realDBPath := filepath.Join(tmpDir, "real.json")
	symlinkPath := filepath.Join(tmpDir, "symlink.json")

	if err := os.Symlink(realDBPath, symlinkPath); err != nil {
		t.Fatal(err)
	}

	resetTestDB(t, symlinkPath)

	err := EnsureStore(t.Context())
	if err == nil {
		t.Fatal("expected EnsureStore to fail when dbPath is a symlink")
	}

	expectedErrMsg := "is not a regular file"
	if !strings.Contains(err.Error(), expectedErrMsg) {
		t.Fatalf("expected error containing %q, got: %v", expectedErrMsg, err)
	}
}

func TestDuplicateInteractionIDRejected(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	dup := "inter-dup"
	firstID, err := SaveTask(t.Context(), "q1", "model", &dup, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveTask(t.Context(), "q2", "model", &dup, nil); err == nil || !strings.Contains(err.Error(), "duplicate interaction_id") {
		t.Fatalf("expected duplicate interaction_id error on SaveTask, got: %v", err)
	}

	secondID, err := SaveTask(t.Context(), "q2", "model", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateTask(t.Context(), secondID, "COMPLETED", nil, &dup); err == nil || !strings.Contains(err.Error(), "duplicate interaction_id") {
		t.Fatalf("expected duplicate interaction_id error on UpdateTask, got: %v", err)
	}
	if err := UpdateTask(t.Context(), firstID, "COMPLETED", nil, &dup); err != nil {
		t.Fatalf("expected updating same task with its own interaction_id to succeed, got: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.json")
	resetTestDB(t, dbPath)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name string
		fn   func() error
	}{
		{name: "EnsureStore", fn: func() error { return EnsureStore(ctx) }},
		{name: "SaveTask", fn: func() error {
			_, err := SaveTask(ctx, "q", "m", nil, nil)
			return err
		}},
		{name: "UpdateTask", fn: func() error { return UpdateTask(ctx, 1, "FAILED", nil, nil) }},
		{name: "GetTask", fn: func() error {
			_, err := GetTask(ctx, 1)
			return err
		}},
		{name: "GetRecentTasks", fn: func() error {
			_, err := GetRecentTasks(ctx, 5)
			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.fn(); !errors.Is(err, context.Canceled) {
				t.Fatalf("%s error = %v, want context.Canceled", tt.name, err)
			}
		})
	}
}

func BenchmarkGetRecentTasks(b *testing.B) {
	dbPath := filepath.Join(b.TempDir(), "bench.json")
	if err := ResetDBForTesting(); err != nil {
		b.Fatal(err)
	}
	oldPath := config.DbPath
	config.DbPath = dbPath
	defer func() {
		if err := ResetDBForTesting(); err != nil {
			b.Errorf("failed to reset history store: %v", err)
		}
		config.DbPath = oldPath
	}()

	for i := 0; i < 100; i++ {
		interaction := "inter-" + string(rune('0'+i))
		parent := "parent-123"
		if _, err := SaveTask(b.Context(), "query string for benchmark", "model-name", &interaction, &parent); err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tasks, err := GetRecentTasks(b.Context(), 100)
		if err != nil {
			b.Fatal(err)
		}
		if len(tasks) != 100 {
			b.Fatalf("got %d tasks, want 100", len(tasks))
		}
	}
}
