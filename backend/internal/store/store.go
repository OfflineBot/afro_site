package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrNotFound = errors.New("not found")

// ErrConflict reports a violated unique constraint, e.g. a duplicate name.
var ErrConflict = errors.New("conflict")

// ErrInvalidRef reports a score pointing at a subject or task that does not exist.
var ErrInvalidRef = errors.New("invalid reference")

type Store struct{ db *sql.DB }

type Subject struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Note      string `json:"note"`
	Position  int    `json:"position"`
	Reference bool   `json:"reference"`
	// Size is a parameter count in billions, nil when unknown.
	Size     *float64 `json:"size"`
	Archived bool     `json:"archived"`
	// SetID is nil for a subject that has not been put into a task set yet.
	SetID *int `json:"set_id"`
}

type Task struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Archived bool   `json:"archived"`
	SetID    int    `json:"set_id"`
}

type TaskSet struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Default  bool   `json:"default"`
}

// A Score row exists as soon as a task is marked computed; Value stays nil until
// the number itself is known.
type Score struct {
	SubjectID int      `json:"subject_id"`
	TaskID    int      `json:"task_id"`
	Value     *float64 `json:"value"`
	Computed  bool     `json:"computed"`
}

// Open opens the database file, creating it and its directory on first start.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// One writer at a time is all SQLite allows; a single connection keeps it from
	// ever answering "database is locked".
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() { s.db.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS task_sets (
			id         INTEGER PRIMARY KEY,
			name       TEXT NOT NULL UNIQUE,
			position   INTEGER NOT NULL DEFAULT 0,
			is_default BOOLEAN NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS subjects (
			id        INTEGER PRIMARY KEY,
			name      TEXT NOT NULL,
			note      TEXT NOT NULL DEFAULT '',
			position  INTEGER NOT NULL DEFAULT 0,
			reference BOOLEAN NOT NULL DEFAULT 0,
			size      REAL CHECK (size > 0),
			archived  BOOLEAN NOT NULL DEFAULT 0,
			-- NULL for a subject that has not been put into a task set yet.
			set_id    INTEGER REFERENCES task_sets(id)
		);
		CREATE TABLE IF NOT EXISTS tasks (
			id       INTEGER PRIMARY KEY,
			name     TEXT NOT NULL,
			position INTEGER NOT NULL DEFAULT 0,
			archived BOOLEAN NOT NULL DEFAULT 0,
			set_id   INTEGER NOT NULL REFERENCES task_sets(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS scores (
			subject_id INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
			task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			value      REAL CHECK (value >= 0 AND value <= 100),
			computed   BOOLEAN NOT NULL DEFAULT 0,
			PRIMARY KEY (subject_id, task_id)
		);

		-- Names only have to be unique inside a set, so two sets can both have "Math"
		-- and a model measured again in a later generation keeps its name.
		CREATE UNIQUE INDEX IF NOT EXISTS tasks_set_name_key ON tasks (set_id, name);
		CREATE UNIQUE INDEX IF NOT EXISTS subjects_set_name_key ON subjects (set_id, name);

		-- A fresh board starts with one set, and exactly one set is the one the board
		-- opens with.
		INSERT INTO task_sets (name, position)
			SELECT 'Set 1', 1 WHERE NOT EXISTS (SELECT 1 FROM task_sets);
		UPDATE task_sets SET is_default = 1
			WHERE id = (SELECT id FROM task_sets ORDER BY position, id LIMIT 1)
			  AND NOT EXISTS (SELECT 1 FROM task_sets WHERE is_default);
	`)
	return err
}

// Subjects leaves the archive out unless withArchived is set; only an admin sees it.
func (s *Store) Subjects(ctx context.Context, withArchived bool) ([]Subject, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, note, position, reference, size, archived, set_id FROM subjects
		 WHERE ?1 OR NOT archived ORDER BY position, id`, withArchived)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Subject, error) {
		var v Subject
		return v, r.Scan(&v.ID, &v.Name, &v.Note, &v.Position, &v.Reference, &v.Size,
			&v.Archived, &v.SetID)
	})
}

func (s *Store) CreateSubject(ctx context.Context, name, note string, reference bool, size *float64, setID *int) (Subject, error) {
	v := Subject{Name: name, Note: note, Reference: reference, Size: size, SetID: setID}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO subjects (name, note, position, reference, size, set_id)
		 VALUES (?1, ?2, (SELECT COALESCE(MAX(position), 0) + 1 FROM subjects), ?3, ?4, ?5)
		 RETURNING id, position`, name, note, reference, size, setID).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

// MoveSubject puts a subject into a task set, or out of every set when setID is nil.
func (s *Store) MoveSubject(ctx context.Context, id int, setID *int) (Subject, error) {
	v := Subject{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE subjects SET set_id = ?2, position =
		   (SELECT COALESCE(MAX(position), 0) + 1 FROM subjects WHERE set_id IS ?2)
		 WHERE id = ?1
		 RETURNING name, note, position, reference, size, archived, set_id`,
		id, setID).Scan(&v.Name, &v.Note, &v.Position, &v.Reference, &v.Size, &v.Archived, &v.SetID)
	return v, wrap(err)
}

func (s *Store) SetDefaultTaskSet(ctx context.Context, id int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE task_sets SET is_default = (id = ?1)`, id); err != nil {
		return wrap(err)
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_sets WHERE id = ?1)`, id).
		Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) UpdateSubject(ctx context.Context, id int, name, note string, reference bool, size *float64) (Subject, error) {
	v := Subject{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE subjects SET name = ?2, note = ?3, reference = ?4, size = ?5
		 WHERE id = ?1 RETURNING name, note, position, reference, size, set_id`,
		id, name, note, reference, size).Scan(&v.Name, &v.Note, &v.Position, &v.Reference,
		&v.Size, &v.SetID)
	return v, wrap(err)
}

// Restoring puts the row back at the end, since its old position was reused meanwhile.
func (s *Store) ArchiveSubject(ctx context.Context, id int, archived bool) (Subject, error) {
	v := Subject{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE subjects SET archived = ?2, position = CASE WHEN ?2 THEN position
		   ELSE (SELECT COALESCE(MAX(position), 0) + 1 FROM subjects s
		         WHERE NOT s.archived AND s.set_id IS subjects.set_id) END
		 WHERE id = ?1 RETURNING name, note, position, reference, size, archived, set_id`,
		id, archived).Scan(&v.Name, &v.Note, &v.Position, &v.Reference, &v.Size, &v.Archived,
		&v.SetID)
	return v, wrap(err)
}

func (s *Store) Tasks(ctx context.Context, withArchived bool) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, position, archived, set_id FROM tasks
		 WHERE ?1 OR NOT archived ORDER BY position, id`, withArchived)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Task, error) {
		var v Task
		return v, r.Scan(&v.ID, &v.Name, &v.Position, &v.Archived, &v.SetID)
	})
}

func (s *Store) TaskSets(ctx context.Context) ([]TaskSet, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, position, is_default FROM task_sets ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (TaskSet, error) {
		var v TaskSet
		return v, r.Scan(&v.ID, &v.Name, &v.Position, &v.Default)
	})
}

func (s *Store) CreateTaskSet(ctx context.Context, name string) (TaskSet, error) {
	v := TaskSet{Name: name}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO task_sets (name, position)
		 VALUES (?1, (SELECT COALESCE(MAX(position), 0) + 1 FROM task_sets))
		 RETURNING id, position`, name).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

func (s *Store) UpdateTaskSet(ctx context.Context, id int, name string) (TaskSet, error) {
	v := TaskSet{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE task_sets SET name = ?2 WHERE id = ?1 RETURNING name, position`,
		id, name).Scan(&v.Name, &v.Position)
	return v, wrap(err)
}

func (s *Store) CreateTask(ctx context.Context, setID int, name string) (Task, error) {
	v := Task{Name: name, SetID: setID}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO tasks (name, position, set_id)
		 VALUES (?1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tasks WHERE set_id = ?2), ?2)
		 RETURNING id, position`, name, setID).Scan(&v.ID, &v.Position)
	return v, wrap(err)
}

func (s *Store) UpdateTask(ctx context.Context, id int, name string) (Task, error) {
	v := Task{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE tasks SET name = ?2 WHERE id = ?1 RETURNING name, position, set_id`,
		id, name).Scan(&v.Name, &v.Position, &v.SetID)
	return v, wrap(err)
}

func (s *Store) ReorderSubjects(ctx context.Context, ids []int) error {
	return s.reorder(ctx, "subjects", ids)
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

	for i, id := range ids {
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET position = ?2 WHERE id = ?1`, id, i+1)
		if err != nil {
			return wrap(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Store) ArchiveTask(ctx context.Context, id int, archived bool) (Task, error) {
	v := Task{ID: id}
	err := s.db.QueryRowContext(ctx,
		`UPDATE tasks SET archived = ?2, position = CASE WHEN ?2 THEN position
		   ELSE (SELECT COALESCE(MAX(position), 0) + 1 FROM tasks t
		         WHERE NOT t.archived AND t.set_id = tasks.set_id) END
		 WHERE id = ?1 RETURNING name, position, archived, set_id`,
		id, archived).Scan(&v.Name, &v.Position, &v.Archived, &v.SetID)
	return v, wrap(err)
}

func (s *Store) Scores(ctx context.Context) ([]Score, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT subject_id, task_id, value, computed FROM scores`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r *sql.Rows) (Score, error) {
		var v Score
		return v, r.Scan(&v.SubjectID, &v.TaskID, &v.Value, &v.Computed)
	})
}

func (s *Store) SetScore(ctx context.Context, sc Score) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO scores (subject_id, task_id, value, computed) VALUES (?1, ?2, ?3, ?4)
		ON CONFLICT (subject_id, task_id)
		DO UPDATE SET value = EXCLUDED.value, computed = EXCLUDED.computed`,
		sc.SubjectID, sc.TaskID, sc.Value, sc.Computed)
	return wrap(err)
}

func (s *Store) DeleteScore(ctx context.Context, subjectID, taskID int) error {
	return s.exec(ctx, `DELETE FROM scores WHERE subject_id = ?1 AND task_id = ?2`, subjectID, taskID)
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
