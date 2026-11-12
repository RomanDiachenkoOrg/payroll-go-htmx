package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

var (
	ErrDepartmentInUse      = errors.New("department has active employees")
	ErrDepartmentHasHistory = errors.New("department still has inactive employee records")
)

type Department struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	CostCenter      string `json:"cost_center"`
	ActiveEmployees int    `json:"active_employees"`
	TotalEmployees  int    `json:"total_employees"`
	CreatedAt       string `json:"created_at"`
}

const departmentSelect = `
SELECT d.id, d.name, d.cost_center, d.created_at,
       COALESCE(SUM(CASE WHEN e.active = 1 THEN 1 ELSE 0 END), 0),
       COUNT(e.id)
FROM departments d
LEFT JOIN employees e ON e.department_id = d.id`

func scanDepartment(sc interface{ Scan(...any) error }) (Department, error) {
	var d Department
	err := sc.Scan(&d.ID, &d.Name, &d.CostCenter, &d.CreatedAt, &d.ActiveEmployees, &d.TotalEmployees)
	return d, err
}

func (s *Store) ListDepartments(ctx context.Context) ([]Department, error) {
	rows, err := s.db.QueryContext(ctx, departmentSelect+` GROUP BY d.id ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Department
	for rows.Next() {
		d, err := scanDepartment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDepartment(ctx context.Context, id int64) (Department, error) {
	d, err := scanDepartment(s.db.QueryRowContext(ctx, departmentSelect+` WHERE d.id = ? GROUP BY d.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

type DepartmentInput struct {
	Name       string
	CostCenter string
}

func (in *DepartmentInput) Validate() FieldErrors {
	errs := FieldErrors{}
	in.Name = strings.TrimSpace(in.Name)
	in.CostCenter = strings.TrimSpace(in.CostCenter)
	if in.Name == "" {
		errs.Add("name", "Name is required.")
	} else if len(in.Name) > 80 {
		errs.Add("name", "Name must be 80 characters or fewer.")
	}
	if len(in.CostCenter) > 20 {
		errs.Add("cost_center", "Cost center must be 20 characters or fewer.")
	}
	return errs
}

func (s *Store) DepartmentNameTaken(ctx context.Context, name string, excludeID int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM departments WHERE name = ? COLLATE NOCASE AND id <> ?`, name, excludeID).Scan(&n)
	return n > 0, err
}

func (s *Store) CreateDepartment(ctx context.Context, in DepartmentInput) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO departments (name, cost_center, created_at) VALUES (?, ?, ?)`,
		in.Name, in.CostCenter, s.timestamp())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateDepartment(ctx context.Context, id int64, in DepartmentInput) error {
	res, err := s.db.ExecContext(ctx, `UPDATE departments SET name = ?, cost_center = ? WHERE id = ?`, in.Name, in.CostCenter, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDepartment removes a department that has no employees attached.
func (s *Store) DeleteDepartment(ctx context.Context, id int64) error {
	d, err := s.GetDepartment(ctx, id)
	if err != nil {
		return err
	}
	if d.ActiveEmployees > 0 {
		return ErrDepartmentInUse
	}
	if d.TotalEmployees > 0 {
		return ErrDepartmentHasHistory
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM departments WHERE id = ?`, id)
	return err
}
