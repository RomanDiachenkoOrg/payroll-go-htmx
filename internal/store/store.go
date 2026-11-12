// Package store is the data access layer. All SQL lives here.
package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidState = errors.New("action not allowed in the current state")
	ErrLocked       = errors.New("record is locked")
)

const (
	DateLayout      = "2006-01-02"
	TimestampLayout = "2006-01-02 15:04:05"
)

// Store wraps the database handle.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

func New(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now}
}

// DB exposes the underlying handle (used by seeding and tests).
func (s *Store) DB() *sql.DB { return s.db }

// SetClock overrides the clock used for timestamps.
func (s *Store) SetClock(fn func() time.Time) { s.now = fn }

// Now returns the store clock's current time.
func (s *Store) Now() time.Time { return s.now() }

func (s *Store) timestamp() string { return s.now().UTC().Format(TimestampLayout) }

func (s *Store) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func nullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v != 0} }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// FieldErrors maps form field names to a human readable message.
type FieldErrors map[string]string

func (e FieldErrors) Add(field, msg string) {
	if _, exists := e[field]; !exists {
		e[field] = msg
	}
}

func (e FieldErrors) Any() bool { return len(e) > 0 }

func (e FieldErrors) Error() string {
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e[k])
	}
	return strings.Join(parts, "; ")
}

var emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[A-Za-z]{2,}$`)

// ValidEmail performs a pragmatic email format check.
func ValidEmail(s string) bool { return emailRE.MatchString(s) }

func validDate(s string) (time.Time, bool) {
	t, err := time.Parse(DateLayout, s)
	return t, err == nil
}

// Page holds pagination information shared by list queries.
type Page struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
	Pages   int `json:"pages"`
}

func (p Page) HasPrev() bool { return p.Page > 1 }
func (p Page) HasNext() bool { return p.Page < p.Pages }
func (p Page) Offset() int   { return (p.Page - 1) * p.PerPage }

// First and Last are the 1-based positions of the rows shown on this page.
func (p Page) First() int {
	if p.Total == 0 {
		return 0
	}
	return p.Offset() + 1
}

func (p Page) Last() int {
	last := p.Offset() + p.PerPage
	if last > p.Total {
		last = p.Total
	}
	return last
}
