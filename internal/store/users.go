package store

import (
	"context"
	"database/sql"
	"errors"
)

const (
	RoleAdmin    = "admin"
	RoleManager  = "manager"
	RoleEmployee = "employee"
)

type User struct {
	ID             int64  `json:"id"`
	Email          string `json:"email"`
	PasswordHash   string `json:"-"`
	Role           string `json:"role"`
	EmployeeID     int64  `json:"employee_id,omitempty"`
	DepartmentID   int64  `json:"department_id,omitempty"`
	DepartmentName string `json:"department,omitempty"`
	DisplayName    string `json:"display_name"`
	Active         bool   `json:"active"`
	LastLoginAt    string `json:"last_login_at,omitempty"`
	CreatedAt      string `json:"created_at"`
}

func (u *User) HasRole(roles ...string) bool {
	if u == nil {
		return false
	}
	for _, r := range roles {
		if u.Role == r {
			return true
		}
	}
	return false
}

func (u *User) IsAdmin() bool    { return u.HasRole(RoleAdmin) }
func (u *User) IsManager() bool  { return u.HasRole(RoleManager) }
func (u *User) IsEmployee() bool { return u.HasRole(RoleEmployee) }

// CanApprove reports whether the user may approve timesheets of the given department.
func (u *User) CanApprove(departmentID int64) bool {
	if u.IsAdmin() {
		return true
	}
	return u.IsManager() && u.DepartmentID == departmentID
}

const userSelect = `
SELECT u.id, u.email, u.password_hash, u.role, COALESCE(u.employee_id, 0), COALESCE(u.department_id, 0),
       COALESCE(d.name, ''), COALESCE(e.first_name || ' ' || e.last_name, u.email), u.active,
       COALESCE(u.last_login_at, ''), u.created_at
FROM users u
LEFT JOIN employees e ON e.id = u.employee_id
LEFT JOIN departments d ON d.id = u.department_id`

func scanUser(sc interface{ Scan(...any) error }) (User, error) {
	var u User
	err := sc.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.EmployeeID, &u.DepartmentID, &u.DepartmentName,
		&u.DisplayName, &u.Active, &u.LastLoginAt, &u.CreatedAt)
	return u, err
}

func (s *Store) GetUser(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, userSelect+` WHERE u.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, userSelect+` WHERE u.email = ? COLLATE NOCASE`, email))
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, userSelect+` ORDER BY u.role, u.email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) TouchLogin(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, s.timestamp(), id)
	return err
}

func (s *Store) SetUserActive(ctx context.Context, id int64, active bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET active = ? WHERE id = ?`, boolInt(active), id)
	return err
}
