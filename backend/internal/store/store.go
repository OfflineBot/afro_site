package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrNotFound = errors.New("not found")

var ErrConflict = errors.New("conflict")

var ErrInvalidRef = errors.New("invalid reference")

var ErrQueueFull = errors.New("queue full")

var ErrModelExists = errors.New("model exists")

type UnknownTaskError struct{ Name string }

func (e UnknownTaskError) Error() string { return fmt.Sprintf("unknown task %q", e.Name) }

const MaxPending = 500

type Store struct{ db *sql.DB }

type Group struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type Model struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Note     string `json:"note"`
	Position int    `json:"position"`
	GroupID  *int   `json:"group_id"`
}

type Task struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type Score struct {
	ModelID  int      `json:"model_id"`
	TaskID   int      `json:"task_id"`
	Value    *float64 `json:"value"`
	Computed bool     `json:"computed"`
}

type Submission struct {
	ID        int                `json:"id"`
	Group     string             `json:"group"`
	Model     string             `json:"model"`
	Note      string             `json:"note"`
	Scores    map[string]float64 `json:"scores"`
	CreatedAt string             `json:"created_at"`
}

func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() { s.db.Close() }

const schema = `
	CREATE TABLE IF NOT EXISTS model_groups (
		id       INTEGER PRIMARY KEY,
		name     TEXT NOT NULL UNIQUE,
		position INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS models (
		id       INTEGER PRIMARY KEY,
		name     TEXT NOT NULL UNIQUE,
		note     TEXT NOT NULL DEFAULT '',
		position INTEGER NOT NULL DEFAULT 0,
		group_id INTEGER REFERENCES model_groups(id) ON DELETE SET NULL
	);
	CREATE TABLE IF NOT EXISTS tasks (
		id       INTEGER PRIMARY KEY,
		name     TEXT NOT NULL UNIQUE,
		position INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS scores (
		model_id INTEGER NOT NULL REFERENCES models(id) ON DELETE CASCADE,
		task_id  INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		value    REAL CHECK (value >= 0 AND value <= 100),
		computed BOOLEAN NOT NULL DEFAULT 0,
		PRIMARY KEY (model_id, task_id)
	);
	CREATE TABLE IF NOT EXISTS submissions (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		group_name TEXT NOT NULL,
		model_name TEXT NOT NULL,
		note       TEXT NOT NULL DEFAULT '',
		scores     TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	);
`

const fromTaskSets = `
	ALTER TABLE scores RENAME TO old_scores;
	ALTER TABLE subjects RENAME TO old_subjects;
	ALTER TABLE tasks RENAME TO old_tasks;
` + schema + `
	CREATE TEMP TABLE keep AS
		SELECT id FROM task_sets ORDER BY is_default DESC, position, id LIMIT 1;

	INSERT INTO tasks (id, name, position)
		SELECT id, name, ROW_NUMBER() OVER (ORDER BY archived, position, id)
		FROM old_tasks WHERE set_id = (SELECT id FROM keep);

	INSERT INTO models (id, name, note, position)
		SELECT id, name, note, ROW_NUMBER() OVER (ORDER BY archived, position, id)
		FROM old_subjects WHERE set_id = (SELECT id FROM keep);

	INSERT INTO scores (model_id, task_id, value, computed)
		SELECT subject_id, task_id, value, computed FROM old_scores
		WHERE subject_id IN (SELECT id FROM models) AND task_id IN (SELECT id FROM tasks);

	DROP TABLE old_scores;
	DROP TABLE old_subjects;
	DROP TABLE old_tasks;
	DROP TABLE task_sets;
	DROP TABLE keep;
`

func (s *Store) Migrate(ctx context.Context) error {
	var legacy bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'task_sets')`).
		Scan(&legacy); err != nil {
		return err
	}
	if !legacy {
		_, err := s.db.ExecContext(ctx, schema)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, fromTaskSets); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Groups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, position FROM model_groups ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Group, error) {
		var v Group
		return v, r.Scan(&v.ID, &v.Name, &v.Position)
	})
}

func (s *Store) CreateGroup(ctx context.Context, name string) (Group, error) {
	v := Group{Name: name}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO model_groups (name, position)
		 VALUES (?1, (SELECT COALESCE(MAX(position), 0) + 1 FROM model_groups))
		 RETURNING id, position`, name).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

func (s *Store) RenameGroup(ctx context.Context, id int, name string) (Group, error) {
	v := Group{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE model_groups SET name = ?2 WHERE id = ?1 RETURNING name, position`, id, name).
		Scan(&v.Name, &v.Position)
	return v, wrap(err)
}

func (s *Store) DeleteGroup(ctx context.Context, id int) error {
	return s.exec(ctx, `DELETE FROM model_groups WHERE id = ?1`, id)
}

func (s *Store) Models(ctx context.Context) ([]Model, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, note, position, group_id FROM models ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Model, error) {
		var v Model
		return v, r.Scan(&v.ID, &v.Name, &v.Note, &v.Position, &v.GroupID)
	})
}

func (s *Store) CreateModel(ctx context.Context, name string, groupID *int) (Model, error) {
	return createModel(ctx, s.db, name, "", groupID)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func createModel(ctx context.Context, q querier, name, note string, groupID *int) (Model, error) {
	v := Model{Name: name, Note: note, GroupID: groupID}
	err := q.QueryRowContext(ctx,
		`INSERT INTO models (name, note, position, group_id)
		 VALUES (?1, ?2, (SELECT COALESCE(MAX(position), 0) + 1 FROM models), ?3)
		 RETURNING id, position`, name, note, groupID).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

func (s *Store) UpdateModel(ctx context.Context, id int, name, note string, groupID *int) (Model, error) {
	v := Model{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE models SET name = ?2, note = ?3, group_id = ?4,
		   position = CASE WHEN group_id IS ?4 THEN position
		     ELSE (SELECT COALESCE(MAX(position), 0) + 1 FROM models) END
		 WHERE id = ?1 RETURNING name, note, position, group_id`,
		id, name, note, groupID).Scan(&v.Name, &v.Note, &v.Position, &v.GroupID)
	return v, wrap(err)
}

func (s *Store) DeleteModel(ctx context.Context, id int) error {
	return s.exec(ctx, `DELETE FROM models WHERE id = ?1`, id)
}

func (s *Store) Tasks(ctx context.Context) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, position FROM tasks ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Task, error) {
		var v Task
		return v, r.Scan(&v.ID, &v.Name, &v.Position)
	})
}

func (s *Store) CreateTask(ctx context.Context, name string) (Task, error) {
	v := Task{Name: name}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO tasks (name, position)
		 VALUES (?1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tasks))
		 RETURNING id, position`, name).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

func (s *Store) RenameTask(ctx context.Context, id int, name string) (Task, error) {
	v := Task{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE tasks SET name = ?2 WHERE id = ?1 RETURNING name, position`, id, name).
		Scan(&v.Name, &v.Position)
	return v, wrap(err)
}

func (s *Store) DeleteTask(ctx context.Context, id int) error {
	return s.exec(ctx, `DELETE FROM tasks WHERE id = ?1`, id)
}

func (s *Store) ReorderGroups(ctx context.Context, ids []int) error {
	return s.reorder(ctx, "model_groups", ids)
}

func (s *Store) ReorderModels(ctx context.Context, ids []int) error {
	return s.reorder(ctx, "models", ids)
}

func (s *Store) ReorderTasks(ctx context.Context, ids []int) error {
	return s.reorder(ctx, "tasks", ids)
}

func (s *Store) reorder(ctx context.Context, table string, ids []int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var base int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MIN(position), 1) FROM `+table+` WHERE id IN (SELECT value FROM json_each(?1))`,
		jsonIDs(ids)).Scan(&base); err != nil {
		return err
	}
	for i, id := range ids {
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET position = ?2 WHERE id = ?1`, id, base+i)
		if err != nil {
			return wrap(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func jsonIDs(ids []int) string {
	b, _ := json.Marshal(ids)
	return string(b)
}

func (s *Store) Scores(ctx context.Context) ([]Score, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT model_id, task_id, value, computed FROM scores`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Score, error) {
		var v Score
		return v, r.Scan(&v.ModelID, &v.TaskID, &v.Value, &v.Computed)
	})
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func setScore(ctx context.Context, e execer, sc Score) error {
	_, err := e.ExecContext(ctx, `
		INSERT INTO scores (model_id, task_id, value, computed) VALUES (?1, ?2, ?3, ?4)
		ON CONFLICT (model_id, task_id)
		DO UPDATE SET value = EXCLUDED.value, computed = EXCLUDED.computed`,
		sc.ModelID, sc.TaskID, sc.Value, sc.Computed)
	return wrap(err)
}

func (s *Store) SetScore(ctx context.Context, sc Score) error {
	return setScore(ctx, s.db, sc)
}

func (s *Store) DeleteScore(ctx context.Context, modelID, taskID int) error {
	return s.exec(ctx, `DELETE FROM scores WHERE model_id = ?1 AND task_id = ?2`, modelID, taskID)
}

func (s *Store) Submissions(ctx context.Context) ([]Submission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, group_name, model_name, note, scores, created_at FROM submissions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Submission, error) {
		var v Submission
		var raw string
		if err := r.Scan(&v.ID, &v.Group, &v.Model, &v.Note, &raw, &v.CreatedAt); err != nil {
			return v, err
		}
		return v, json.Unmarshal([]byte(raw), &v.Scores)
	})
}

func (s *Store) PendingCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM submissions`).Scan(&n)
	return n, err
}

func (s *Store) CreateSubmission(ctx context.Context, v Submission) (Submission, error) {
	tasks, err := s.Tasks(ctx)
	if err != nil {
		return v, err
	}
	known := map[string]bool{}
	for _, t := range tasks {
		known[t.Name] = true
	}
	for name := range v.Scores {
		if !known[name] {
			return v, UnknownTaskError{name}
		}
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM models WHERE name = ?1)`, v.Model).Scan(&exists); err != nil {
		return v, err
	}
	if exists {
		return v, ErrModelExists
	}
	n, err := s.PendingCount(ctx)
	if err != nil {
		return v, err
	}
	if n >= MaxPending {
		return v, ErrQueueFull
	}
	raw, err := json.Marshal(v.Scores)
	if err != nil {
		return v, err
	}
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO submissions (group_name, model_name, note, scores) VALUES (?1, ?2, ?3, ?4)
		 RETURNING id, created_at`, v.Group, v.Model, v.Note, string(raw)).Scan(&v.ID, &v.CreatedAt)
	return v, wrap(err)
}

func (s *Store) DeleteSubmission(ctx context.Context, id int) error {
	return s.exec(ctx, `DELETE FROM submissions WHERE id = ?1`, id)
}

type Override struct {
	Model *string
	Group *string
	Note  *string
}

func (s *Store) ApproveSubmission(ctx context.Context, id int, o Override) (Model, error) {
	var m Model
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return m, err
	}
	defer tx.Rollback()

	var sub Submission
	var raw string
	if err := tx.QueryRowContext(ctx,
		`SELECT group_name, model_name, note, scores FROM submissions WHERE id = ?1`, id).
		Scan(&sub.Group, &sub.Model, &sub.Note, &raw); err != nil {
		return m, wrap(err)
	}
	if err := json.Unmarshal([]byte(raw), &sub.Scores); err != nil {
		return m, err
	}
	if o.Model != nil {
		sub.Model = *o.Model
	}
	if o.Group != nil {
		sub.Group = *o.Group
	}
	if o.Note != nil {
		sub.Note = *o.Note
	}

	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM models WHERE name = ?1)`, sub.Model).Scan(&exists); err != nil {
		return m, err
	}
	if exists {
		return m, ErrModelExists
	}

	var groupID int
	err = tx.QueryRowContext(ctx, `SELECT id FROM model_groups WHERE name = ?1`, sub.Group).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx,
			`INSERT INTO model_groups (name, position)
			 VALUES (?1, (SELECT COALESCE(MAX(position), 0) + 1 FROM model_groups)) RETURNING id`,
			sub.Group).Scan(&groupID)
	}
	if err != nil {
		return m, wrap(err)
	}

	m, err = createModel(ctx, tx, sub.Model, sub.Note, &groupID)
	if err != nil {
		return m, wrap(err)
	}

	for name, value := range sub.Scores {
		var taskID int
		if err := tx.QueryRowContext(ctx, `SELECT id FROM tasks WHERE name = ?1`, name).Scan(&taskID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return m, UnknownTaskError{name}
			}
			return m, err
		}
		v := value
		if err := setScore(ctx, tx, Score{ModelID: m.ID, TaskID: taskID, Value: &v, Computed: true}); err != nil {
			return m, err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM submissions WHERE id = ?1`, id); err != nil {
		return m, err
	}
	return m, tx.Commit()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return wrap(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func collect[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func wrap(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return ErrConflict
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return ErrInvalidRef
		}
	}
	return err
}
