package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"issuebot.local/core"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path, mode string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	setup := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		`CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY,
			delivery_id TEXT NOT NULL UNIQUE,
			repository_id INTEGER NOT NULL,
			repository TEXT NOT NULL,
			issue_number INTEGER NOT NULL,
			pull_request INTEGER NOT NULL,
			comment_id INTEGER NOT NULL,
			actor_id INTEGER NOT NULL,
			actor TEXT NOT NULL,
			command TEXT NOT NULL,
			state TEXT NOT NULL DEFAULT 'queued',
			lease_until INTEGER,
			UNIQUE(repository_id, comment_id)
		)`,
		"CREATE INDEX IF NOT EXISTS tasks_by_state ON tasks(state, id)",
	}
	for _, statement := range setup {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("initialize task store: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS store_mode (
		id INTEGER PRIMARY KEY CHECK (id = 1), mode TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, "INSERT OR IGNORE INTO store_mode VALUES (1, ?)", mode); err != nil {
		db.Close()
		return nil, err
	}
	var currentMode string
	if err := db.QueryRowContext(ctx, "SELECT mode FROM store_mode WHERE id = 1").Scan(&currentMode); err != nil {
		db.Close()
		return nil, err
	}
	if currentMode != mode {
		db.Close()
		return nil, fmt.Errorf("task database belongs to %s mode", currentMode)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Enqueue(ctx context.Context, req core.Request) (bool, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO tasks
		(delivery_id, repository_id, repository, issue_number, pull_request, comment_id, actor_id, actor, command)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		req.DeliveryID, req.RepositoryID, req.Repository, req.Number, req.PullRequest,
		req.CommentID, req.ActorID, req.Actor, req.Command)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) Claim(ctx context.Context, lease time.Duration) (*core.Task, error) {
	now := time.Now()
	// An interrupted task may have published before the crash. Keep its ID for reconciliation.
	if _, err := s.db.ExecContext(ctx, `UPDATE tasks SET state = 'indeterminate', lease_until = NULL
		WHERE state = 'running' AND lease_until <= ?`, now.UnixMilli()); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx, `UPDATE tasks SET state = 'running', lease_until = ?
		WHERE id = (SELECT id FROM tasks WHERE state = 'queued' ORDER BY id LIMIT 1)
		RETURNING id, delivery_id, repository_id, repository, issue_number, pull_request, comment_id,
			actor_id, actor, command`, now.Add(lease).UnixMilli())
	var task core.Task
	err := row.Scan(&task.ID, &task.DeliveryID, &task.RepositoryID, &task.Repository, &task.Number,
		&task.PullRequest, &task.CommentID, &task.ActorID, &task.Actor, &task.Command)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (s *Store) Finish(ctx context.Context, id int64, state core.State) error {
	switch state {
	case core.Succeeded, core.Failed, core.Indeterminate:
	default:
		return fmt.Errorf("invalid terminal state %q", state)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE tasks SET state = ?, lease_until = NULL
		WHERE id = ? AND state = 'running'`, state, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("could not finish task %d (updated %d rows, database error %v)", id, n, err)
	}
	return nil
}
