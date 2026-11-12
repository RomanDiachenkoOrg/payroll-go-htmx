package store

import (
	"context"
	"strings"
)

type AuditEntry struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id,omitempty"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Entity    string `json:"entity"`
	EntityID  int64  `json:"entity_id,omitempty"`
	Details   string `json:"details"`
	CreatedAt string `json:"created_at"`
}

// Audit appends an entry to the audit log.
func (s *Store) Audit(ctx context.Context, u *User, action, entity string, entityID int64, details string) error {
	actor := "system"
	var userID int64
	if u != nil {
		actor = u.Email
		userID = u.ID
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log (user_id, actor, action, entity, entity_id, details, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		nullInt(userID), actor, action, entity, nullInt(entityID), details, s.timestamp())
	return err
}

// AuditAt inserts an entry with an explicit timestamp (used when seeding).
func (s *Store) AuditAt(ctx context.Context, u *User, action, entity string, entityID int64, details, at string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log (user_id, actor, action, entity, entity_id, details, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		nullInt(u.ID), u.Email, action, entity, nullInt(entityID), details, at)
	return err
}

type AuditFilter struct {
	Action string
	Entity string
	Actor  string
	Limit  int
}

func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEntry, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}
	if f.Entity != "" {
		where = append(where, "entity = ?")
		args = append(args, f.Entity)
	}
	if a := strings.TrimSpace(f.Actor); a != "" {
		where = append(where, "actor LIKE ?")
		args = append(args, "%"+a+"%")
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, COALESCE(user_id, 0), actor, action, entity, COALESCE(entity_id, 0), details, created_at
FROM audit_log WHERE `+strings.Join(where, " AND ")+` ORDER BY created_at DESC, id DESC LIMIT ?`, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.UserID, &a.Actor, &a.Action, &a.Entity, &a.EntityID, &a.Details, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AuditFacets returns the distinct actions and entities for filter dropdowns.
func (s *Store) AuditFacets(ctx context.Context) (actions, entities []string, err error) {
	load := func(col string) ([]string, error) {
		rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT `+col+` FROM audit_log ORDER BY 1`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}
	if actions, err = load("action"); err != nil {
		return
	}
	entities, err = load("entity")
	return
}
