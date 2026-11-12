package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
)

const (
	TimesheetDraft     = "draft"
	TimesheetSubmitted = "submitted"
	TimesheetApproved  = "approved"
	TimesheetRejected  = "rejected"
)

var TimesheetStatuses = []string{TimesheetDraft, TimesheetSubmitted, TimesheetApproved, TimesheetRejected}

var (
	ErrDuplicateWeek  = errors.New("a timesheet for this week already exists")
	ErrEmptyTimesheet = errors.New("cannot submit a timesheet with no hours")
)

var DayNames = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

type Timesheet struct {
	ID           int64      `json:"id"`
	EmployeeID   int64      `json:"employee_id"`
	EmployeeName string     `json:"employee_name"`
	DepartmentID int64      `json:"department_id"`
	WeekStart    string     `json:"week_start"`
	Status       string     `json:"status"`
	RejectReason string     `json:"reject_reason,omitempty"`
	SubmittedAt  string     `json:"submitted_at,omitempty"`
	DecidedAt    string     `json:"decided_at,omitempty"`
	DecidedBy    string     `json:"decided_by,omitempty"`
	TotalHours   float64    `json:"total_hours"`
	Hours        [7]float64 `json:"hours"`
}

func (t Timesheet) Editable() bool {
	return t.Status == TimesheetDraft || t.Status == TimesheetRejected
}

func (t Timesheet) Submittable() bool { return t.Status == TimesheetDraft && t.TotalHours > 0 }
func (t Timesheet) Decidable() bool   { return t.Status == TimesheetSubmitted }

func (t Timesheet) Overtime() float64 {
	_, ot := payroll.SplitWeek(t.TotalHours)
	return ot
}

func (t Timesheet) WeekEnd() string {
	ws, err := time.Parse(DateLayout, t.WeekStart)
	if err != nil {
		return ""
	}
	return ws.AddDate(0, 0, 6).Format(DateLayout)
}

// TimesheetDay is a convenience view for rendering one day of the week.
type TimesheetDay struct {
	Index int
	Name  string
	Date  string
	Hours float64
}

func (t Timesheet) Days() []TimesheetDay {
	ws, _ := time.Parse(DateLayout, t.WeekStart)
	days := make([]TimesheetDay, 7)
	for i := range days {
		d := ""
		if !ws.IsZero() {
			d = ws.AddDate(0, 0, i).Format("Jan 2")
		}
		days[i] = TimesheetDay{Index: i, Name: DayNames[i], Date: d, Hours: t.Hours[i]}
	}
	return days
}

type TimesheetFilter struct {
	Status       string
	DepartmentID int64
	EmployeeID   int64
	Limit        int
}

const timesheetSelect = `
SELECT t.id, t.employee_id, e.first_name || ' ' || e.last_name, e.department_id, t.week_start, t.status,
       COALESCE(t.reject_reason, ''), COALESCE(t.submitted_at, ''), COALESCE(t.decided_at, ''), COALESCE(u.email, ''),
       COALESCE((SELECT SUM(hours) FROM timesheet_entries te WHERE te.timesheet_id = t.id), 0)
FROM timesheets t
JOIN employees e ON e.id = t.employee_id
LEFT JOIN users u ON u.id = t.decided_by`

func scanTimesheet(sc interface{ Scan(...any) error }) (Timesheet, error) {
	var t Timesheet
	err := sc.Scan(&t.ID, &t.EmployeeID, &t.EmployeeName, &t.DepartmentID, &t.WeekStart, &t.Status,
		&t.RejectReason, &t.SubmittedAt, &t.DecidedAt, &t.DecidedBy, &t.TotalHours)
	return t, err
}

func (s *Store) ListTimesheets(ctx context.Context, f TimesheetFilter) ([]Timesheet, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.Status != "" {
		where = append(where, "t.status = ?")
		args = append(args, f.Status)
	}
	if f.DepartmentID > 0 {
		where = append(where, "e.department_id = ?")
		args = append(args, f.DepartmentID)
	}
	if f.EmployeeID > 0 {
		where = append(where, "t.employee_id = ?")
		args = append(args, f.EmployeeID)
	}
	if f.Limit <= 0 {
		f.Limit = 200
	}
	q := timesheetSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY t.week_start DESC, e.last_name, e.first_name LIMIT ?"
	rows, err := s.db.QueryContext(ctx, q, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Timesheet
	for rows.Next() {
		t, err := scanTimesheet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTimesheet(ctx context.Context, id int64) (Timesheet, error) {
	t, err := scanTimesheet(s.db.QueryRowContext(ctx, timesheetSelect+` WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT day, hours FROM timesheet_entries WHERE timesheet_id = ?`, id)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var day int
		var h float64
		if err := rows.Scan(&day, &h); err != nil {
			return t, err
		}
		if day >= 0 && day < 7 {
			t.Hours[day] = h
		}
	}
	return t, rows.Err()
}

func (s *Store) CountTimesheets(ctx context.Context, status string, departmentID int64) (int, error) {
	q := `SELECT COUNT(*) FROM timesheets t JOIN employees e ON e.id = t.employee_id WHERE t.status = ?`
	args := []any{status}
	if departmentID > 0 {
		q += ` AND e.department_id = ?`
		args = append(args, departmentID)
	}
	var n int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

// TimesheetInput is the weekly form. Hours are kept as entered so the form
// can be re-rendered on validation errors.
type TimesheetInput struct {
	EmployeeID int64     `json:"employee_id"`
	WeekStart  string    `json:"week_start"`
	Hours      [7]string `json:"hours"`

	parsed [7]float64
}

func InputFromTimesheet(t Timesheet) TimesheetInput {
	in := TimesheetInput{EmployeeID: t.EmployeeID, WeekStart: t.WeekStart}
	for i, h := range t.Hours {
		in.Hours[i] = strconv.FormatFloat(h, 'f', -1, 64)
	}
	return in
}

func (in *TimesheetInput) Validate() FieldErrors {
	errs := FieldErrors{}
	in.WeekStart = strings.TrimSpace(in.WeekStart)
	if in.EmployeeID <= 0 {
		errs.Add("employee_id", "Select an employee.")
	}
	if _, ok := validDate(in.WeekStart); !ok {
		errs.Add("week_start", "Week start is required.")
	} else if !payroll.IsMonday(in.WeekStart) {
		errs.Add("week_start", "Week must start on a Monday.")
	}
	for i, raw := range in.Hours {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			in.parsed[i] = 0
			continue
		}
		h, err := strconv.ParseFloat(raw, 64)
		if err != nil || h < 0 || h > 24 {
			errs.Add("hours_"+strconv.Itoa(i), DayNames[i]+": hours must be between 0 and 24.")
			continue
		}
		in.parsed[i] = h
	}
	return errs
}

func writeEntries(ctx context.Context, tx *sql.Tx, id int64, hours [7]float64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM timesheet_entries WHERE timesheet_id = ?`, id); err != nil {
		return err
	}
	for day, h := range hours {
		if _, err := tx.ExecContext(ctx, `INSERT INTO timesheet_entries (timesheet_id, day, hours) VALUES (?, ?, ?)`, id, day, h); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateTimesheet(ctx context.Context, in TimesheetInput) (int64, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM timesheets WHERE employee_id = ? AND week_start = ?`, in.EmployeeID, in.WeekStart).Scan(&exists); err != nil {
		return 0, err
	}
	if exists > 0 {
		return 0, ErrDuplicateWeek
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO timesheets (employee_id, week_start, status, created_at) VALUES (?, ?, 'draft', ?)`,
			in.EmployeeID, in.WeekStart, s.timestamp())
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return writeEntries(ctx, tx, id, in.parsed)
	})
	return id, err
}

// UpdateTimesheet replaces the hours. Editing a rejected timesheet moves it
// back to draft so it can be submitted again.
func (s *Store) UpdateTimesheet(ctx context.Context, id int64, in TimesheetInput) error {
	t, err := s.GetTimesheet(ctx, id)
	if err != nil {
		return err
	}
	if !t.Editable() {
		return ErrInvalidState
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE timesheets SET status = 'draft', reject_reason = NULL, decided_at = NULL, decided_by = NULL WHERE id = ?`, id); err != nil {
			return err
		}
		return writeEntries(ctx, tx, id, in.parsed)
	})
}

func (s *Store) SubmitTimesheet(ctx context.Context, id int64) error {
	t, err := s.GetTimesheet(ctx, id)
	if err != nil {
		return err
	}
	if t.Status != TimesheetDraft {
		return ErrInvalidState
	}
	if t.TotalHours <= 0 {
		return ErrEmptyTimesheet
	}
	_, err = s.db.ExecContext(ctx, `UPDATE timesheets SET status = 'submitted', submitted_at = ? WHERE id = ?`, s.timestamp(), id)
	return err
}

// DecideTimesheet approves or rejects a submitted timesheet.
func (s *Store) DecideTimesheet(ctx context.Context, id int64, approve bool, reason string, userID int64) error {
	t, err := s.GetTimesheet(ctx, id)
	if err != nil {
		return err
	}
	if !t.Decidable() {
		return ErrInvalidState
	}
	status := TimesheetApproved
	var reasonVal sql.NullString
	if !approve {
		status = TimesheetRejected
		reasonVal = sql.NullString{String: strings.TrimSpace(reason), Valid: true}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE timesheets SET status = ?, reject_reason = ?, decided_at = ?, decided_by = ? WHERE id = ?`,
		status, reasonVal, s.timestamp(), nullInt(userID), id)
	return err
}

// SetTimesheetStatus is used by the seeder to backfill history.
func (s *Store) SetTimesheetStatus(ctx context.Context, id int64, status, reason, at string, userID int64) error {
	var reasonVal sql.NullString
	if reason != "" {
		reasonVal = sql.NullString{String: reason, Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `UPDATE timesheets SET status = ?, reject_reason = ?, submitted_at = ?, decided_at = CASE WHEN ? IN ('approved','rejected') THEN ? END, decided_by = ? WHERE id = ?`,
		status, reasonVal, at, status, at, nullInt(userID), id)
	return err
}
