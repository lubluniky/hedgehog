package job

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/lubluniky/hedgehog/internal/agent"
	_ "modernc.org/sqlite"
)

// Store persists jobs in a SQLite database.
type Store struct {
	db *sql.DB
}

// NewStore opens (or creates) a SQLite database at path and ensures the
// jobs table exists.
func NewStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite db: %w", err)
	}

	// Enable WAL mode for better concurrent read performance.
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("setting WAL mode: %w", err)
	}

	if err := createTable(db); err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

func createTable(db *sql.DB) error {
	const ddl = `CREATE TABLE IF NOT EXISTS jobs (
		id         TEXT PRIMARY KEY,
		agent      TEXT NOT NULL,
		prompt     TEXT NOT NULL,
		status     TEXT NOT NULL DEFAULT 'pending',
		level      TEXT NOT NULL DEFAULT 'work',
		work_dir   TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		output     TEXT NOT NULL DEFAULT '',
		error      TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT (datetime('now')),
		updated_at DATETIME NOT NULL DEFAULT (datetime('now'))
	)`
	if _, err := db.Exec(ddl); err != nil {
		return fmt.Errorf("creating jobs table: %w", err)
	}
	return nil
}

// Create inserts a new job record.
func (s *Store) Create(j *Job) error {
	const q = `INSERT INTO jobs
		(id, agent, prompt, status, level, work_dir, session_id, output, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q,
		j.ID, j.Agent, j.Prompt, string(j.Status), string(j.Level),
		j.WorkDir, j.SessionID, j.Output, j.Error,
		j.CreatedAt, j.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting job %s: %w", j.ID, err)
	}
	return nil
}

// Update modifies mutable fields of an existing job.
func (s *Store) Update(j *Job) error {
	j.UpdatedAt = time.Now()
	const q = `UPDATE jobs SET
		status = ?, session_id = ?, output = ?, error = ?, updated_at = ?
		WHERE id = ?`
	res, err := s.db.Exec(q,
		string(j.Status), j.SessionID, j.Output, j.Error, j.UpdatedAt, j.ID,
	)
	if err != nil {
		return fmt.Errorf("updating job %s: %w", j.ID, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("job %s not found", j.ID)
	}
	return nil
}

// Get retrieves a single job by ID.
func (s *Store) Get(id string) (*Job, error) {
	const q = `SELECT id, agent, prompt, status, level, work_dir, session_id,
		output, error, created_at, updated_at FROM jobs WHERE id = ?`
	j := &Job{}
	var status, level string
	err := s.db.QueryRow(q, id).Scan(
		&j.ID, &j.Agent, &j.Prompt, &status, &level,
		&j.WorkDir, &j.SessionID, &j.Output, &j.Error,
		&j.CreatedAt, &j.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("job %s not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("querying job %s: %w", id, err)
	}
	j.Status = Status(status)
	j.Level = agent.SecurityLevel(level)
	return j, nil
}

// List returns jobs ordered by creation time (newest first).
// If limit <= 0, all jobs are returned.
func (s *Store) List(limit int) ([]*Job, error) {
	q := `SELECT id, agent, prompt, status, level, work_dir, session_id,
		output, error, created_at, updated_at FROM jobs ORDER BY created_at DESC`
	if limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := s.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("listing jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*Job
	for rows.Next() {
		j := &Job{}
		var status, level string
		if err := rows.Scan(
			&j.ID, &j.Agent, &j.Prompt, &status, &level,
			&j.WorkDir, &j.SessionID, &j.Output, &j.Error,
			&j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning job row: %w", err)
		}
		j.Status = Status(status)
		j.Level = agent.SecurityLevel(level)
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// Delete removes a job by ID.
func (s *Store) Delete(id string) error {
	res, err := s.db.Exec("DELETE FROM jobs WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting job %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("job %s not found", id)
	}
	return nil
}

// Cleanup removes jobs older than the given duration.
func (s *Store) Cleanup(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	res, err := s.db.Exec("DELETE FROM jobs WHERE created_at < ?", cutoff)
	if err != nil {
		return 0, fmt.Errorf("cleaning up jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// Close shuts down the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}
