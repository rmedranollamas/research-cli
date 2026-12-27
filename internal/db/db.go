package db

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/research-cli/internal/config"
)

const timestampLayout = "2006-01-02 15:04:05"

var storeMu sync.Mutex

type Task struct {
	ID            int64  `json:"id"`
	InteractionID string `json:"interaction_id,omitempty"`
	ParentID      string `json:"parent_id,omitempty"`
	Query         string `json:"query"`
	Model         string `json:"model"`
	Status        string `json:"status"`
	Report        string `json:"report,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type storeData struct {
	NextID int64  `json:"next_id"`
	Tasks  []Task `json:"tasks"`
}

func ResetDBForTesting() error {
	storeMu.Lock()
	defer storeMu.Unlock()
	return nil
}

func EnsureStore(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	return ensureStoreLocked(config.DbPath)
}

func ensureStoreLocked(dbPath string) error {
	if dbPath == "" {
		return fmt.Errorf("history file path must not be empty")
	}

	dbDir := filepath.Dir(dbPath)
	if dbDir != "" {
		_, statErr := os.Stat(dbDir)
		if errors.Is(statErr, os.ErrNotExist) {
			if err := os.MkdirAll(dbDir, 0700); err != nil {
				return err
			}
		} else if statErr != nil {
			return statErr
		} else {
			// Secure TOCTOU fallback using os package
			f, openErr := os.Open(dbDir)
			if openErr != nil {
				return openErr
			}
			if chmodErr := f.Chmod(0700); chmodErr != nil {
				return errors.Join(chmodErr, f.Close())
			}
			if closeErr := f.Close(); closeErr != nil {
				return closeErr
			}
		}
	}

	info, err := os.Lstat(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		return saveStoreLocked(dbPath, &storeData{NextID: 1})
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("history file %s is not a regular file", dbPath)
	}

	return os.Chmod(dbPath, 0600)
}

func loadStoreLocked(dbPath string) (*storeData, error) {
	if err := ensureStoreLocked(dbPath); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(dbPath)
	if err != nil {
		return nil, err
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		return &storeData{NextID: 1}, nil
	}

	var data storeData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("failed to parse history file %s: %w", dbPath, err)
	}

	minNextID := int64(1)
	for _, t := range data.Tasks {
		if t.ID >= minNextID {
			minNextID = t.ID + 1
		}
	}
	if data.NextID < minNextID {
		data.NextID = minNextID
	}

	return &data, nil
}

func saveStoreLocked(dbPath string, data *storeData) error {
	payload, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	dbDir := filepath.Dir(dbPath)
	tmp, err := os.CreateTemp(dbDir, ".history-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	cleanup := func(cause error) error {
		if rmErr := os.Remove(tmpPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return errors.Join(cause, rmErr)
		}
		return cause
	}

	if err := tmp.Chmod(0600); err != nil {
		return cleanup(errors.Join(err, tmp.Close()))
	}
	if _, err := tmp.Write(payload); err != nil {
		return cleanup(errors.Join(err, tmp.Close()))
	}
	if err := tmp.Sync(); err != nil {
		return cleanup(errors.Join(err, tmp.Close()))
	}
	if err := tmp.Close(); err != nil {
		return cleanup(err)
	}

	info, err := os.Lstat(dbPath)
	if err == nil && !info.Mode().IsRegular() {
		return cleanup(fmt.Errorf("history file %s is not a regular file", dbPath))
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cleanup(err)
	}

	if err := os.Rename(tmpPath, dbPath); err != nil {
		return cleanup(err)
	}
	return nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func checkUniqueInteractionID(tasks []Task, interactionID string, excludeID int64) error {
	if interactionID == "" {
		return nil
	}
	for _, t := range tasks {
		if t.ID != excludeID && t.InteractionID == interactionID {
			return fmt.Errorf("duplicate interaction_id: %s", interactionID)
		}
	}
	return nil
}

func SaveTask(ctx context.Context, query, model string, interactionID, parentID *string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	dbPath := config.DbPath
	data, err := loadStoreLocked(dbPath)
	if err != nil {
		return 0, err
	}

	interID := derefString(interactionID)
	if err := checkUniqueInteractionID(data.Tasks, interID, 0); err != nil {
		return 0, err
	}

	id := data.NextID
	data.NextID++

	data.Tasks = append(data.Tasks, Task{
		ID:            id,
		InteractionID: interID,
		ParentID:      derefString(parentID),
		Query:         query,
		Model:         model,
		Status:        "PENDING",
		CreatedAt:     time.Now().UTC().Format(timestampLayout),
	})

	if err := saveStoreLocked(dbPath, data); err != nil {
		return 0, err
	}
	return id, nil
}

func UpdateTask(ctx context.Context, taskID int64, status string, report, interactionID *string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	dbPath := config.DbPath
	data, err := loadStoreLocked(dbPath)
	if err != nil {
		return err
	}

	idx := -1
	for i := range data.Tasks {
		if data.Tasks[i].ID == taskID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil
	}

	if interactionID != nil {
		if err := checkUniqueInteractionID(data.Tasks, *interactionID, taskID); err != nil {
			return err
		}
		data.Tasks[idx].InteractionID = *interactionID
	}
	if report != nil {
		data.Tasks[idx].Report = *report
	}
	data.Tasks[idx].Status = status

	return saveStoreLocked(dbPath, data)
}

func GetTask(ctx context.Context, taskID int64) (*Task, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	data, err := loadStoreLocked(config.DbPath)
	if err != nil {
		return nil, err
	}

	for _, t := range data.Tasks {
		if t.ID == taskID {
			taskCopy := t
			return &taskCopy, nil
		}
	}
	return nil, nil
}

func GetRecentTasks(ctx context.Context, limit int) ([]Task, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	data, err := loadStoreLocked(config.DbPath)
	if err != nil {
		return nil, err
	}

	if limit <= 0 {
		return []Task{}, nil
	}

	tasks := make([]Task, len(data.Tasks))
	copy(tasks, data.Tasks)

	slices.SortFunc(tasks, func(a, b Task) int {
		if c := cmp.Compare(b.CreatedAt, a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})

	if len(tasks) > limit {
		tasks = tasks[:limit]
	}
	return tasks, nil
}
