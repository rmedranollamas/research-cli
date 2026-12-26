package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/research-cli/internal/config"
	_ "modernc.org/sqlite"
)

var (
	db   *sql.DB
	dbMu sync.Mutex
)

type Task struct {
	ID            int64
	InteractionID sql.NullString
	ParentID      sql.NullString
	Query         string
	Model         string
	Status        string
	Report        sql.NullString
	CreatedAt     string
}

func ResetDBForTesting() error {
	dbMu.Lock()
	defer dbMu.Unlock()
	if db == nil {
		return nil
	}
	err := db.Close()
	db = nil
	return err
}

func GetDB(ctx context.Context) (*sql.DB, error) {
	dbMu.Lock()
	defer dbMu.Unlock()

	if db != nil {
		return db, nil
	}

	dbPath := config.DbPath
	dbDir := filepath.Dir(dbPath)

	if dbDir != "" {
		_, statErr := os.Stat(dbDir)
		if errors.Is(statErr, os.ErrNotExist) {
			if err := os.MkdirAll(dbDir, 0700); err != nil {
				return nil, err
			}
		} else if statErr != nil {
			return nil, statErr
		} else {
			// Secure TOCTOU fallback using os package
			f, openErr := os.Open(dbDir)
			if openErr != nil {
				return nil, openErr
			}
			if chmodErr := f.Chmod(0700); chmodErr != nil {
				return nil, errors.Join(chmodErr, f.Close())
			}
			if closeErr := f.Close(); closeErr != nil {
				return nil, closeErr
			}
		}
	}

	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	if err := conn.PingContext(ctx); err != nil {
		return nil, errors.Join(err, conn.Close())
	}

	info, err := os.Lstat(dbPath)
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	if !info.Mode().IsRegular() {
		return nil, errors.Join(fmt.Errorf("database file %s is not a regular file", dbPath), conn.Close())
	}

	if err := os.Chmod(dbPath, 0600); err != nil {
		return nil, errors.Join(err, conn.Close())
	}

	if err := initSchema(ctx, conn); err != nil {
		return nil, errors.Join(err, conn.Close())
	}

	db = conn
	return db, nil
}

func initSchema(ctx context.Context, conn *sql.DB) error {
	_, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS research_tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			interaction_id TEXT UNIQUE, 
			parent_id TEXT,
			query TEXT,
			model TEXT,
			status TEXT,
			report TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		return err
	}

	_, err = conn.ExecContext(ctx, "CREATE INDEX IF NOT EXISTS idx_research_tasks_created_at ON research_tasks (created_at)")
	return err
}

func SaveTask(ctx context.Context, query, model string, interactionID, parentID *string) (int64, error) {
	conn, err := GetDB(ctx)
	if err != nil {
		return 0, err
	}

	res, err := conn.ExecContext(
		ctx,
		"INSERT INTO research_tasks (query, model, interaction_id, status, parent_id) VALUES (?, ?, ?, ?, ?)",
		query, model, interactionID, "PENDING", parentID,
	)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

func UpdateTask(ctx context.Context, taskID int64, status string, report, interactionID *string) error {
	conn, err := GetDB(ctx)
	if err != nil {
		return err
	}

	if interactionID != nil {
		_, err = conn.ExecContext(
			ctx,
			"UPDATE research_tasks SET status = ?, report = ?, interaction_id = ? WHERE id = ?",
			status, report, interactionID, taskID,
		)
	} else {
		_, err = conn.ExecContext(
			ctx,
			"UPDATE research_tasks SET status = ?, report = ? WHERE id = ?",
			status, report, taskID,
		)
	}
	return err
}

func GetTask(ctx context.Context, taskID int64) (*Task, error) {
	conn, err := GetDB(ctx)
	if err != nil {
		return nil, err
	}

	row := conn.QueryRowContext(ctx, "SELECT query, report, status FROM research_tasks WHERE id = ?", taskID)
	var t Task
	err = row.Scan(&t.Query, &t.Report, &t.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	t.ID = taskID
	return &t, nil
}

func GetRecentTasks(ctx context.Context, limit int) (tasks []Task, retErr error) {
	conn, err := GetDB(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := conn.QueryContext(
		ctx,
		"SELECT id, query, status, created_at, interaction_id FROM research_tasks ORDER BY created_at DESC LIMIT ?",
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); retErr == nil && closeErr != nil {
			retErr = closeErr
		}
	}()

	capacity := limit
	if capacity < 0 {
		capacity = 0
	}
	tasks = make([]Task, 0, capacity)
	for rows.Next() {
		var t Task
		err := rows.Scan(&t.ID, &t.Query, &t.Status, &t.CreatedAt, &t.InteractionID)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tasks, nil
}
