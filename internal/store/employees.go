package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
)

type Employee struct {
	ID                  int64  `json:"id"`
	FirstName           string `json:"first_name"`
	LastName            string `json:"last_name"`
	Email               string `json:"email"`
	DepartmentID        int64  `json:"department_id"`
	DepartmentName      string `json:"department"`
	Title               string `json:"title"`
	PayType             string `json:"pay_type"`
	AnnualSalaryCents   int64  `json:"annual_salary_cents"`
	HourlyRateCents     int64  `json:"hourly_rate_cents"`
	PensionOptIn        bool   `json:"pension_opt_in"`
	OtherDeductionCents int64  `json:"other_deduction_cents"`
	HireDate            string `json:"hire_date"`
	Active              bool   `json:"active"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

func (e Employee) FullName() string { return e.FirstName + " " + e.LastName }

func (e Employee) IsHourly() bool { return e.PayType == string(payroll.Hourly) }

// PayAmountCents is the annual salary or the hourly rate depending on pay type.
func (e Employee) PayAmountCents() int64 {
	if e.IsHourly() {
		return e.HourlyRateCents
	}
	return e.AnnualSalaryCents
}

func (e Employee) PayLabel() string {
	if e.IsHourly() {
		return payroll.FormatUSD(e.HourlyRateCents) + " / hr"
	}
	return payroll.FormatUSD(e.AnnualSalaryCents) + " / yr"
}

const employeeSelect = `
SELECT e.id, e.first_name, e.last_name, e.email, e.department_id, d.name, e.title, e.pay_type,
       e.annual_salary_cents, e.hourly_rate_cents, e.pension_opt_in, e.other_deduction_cents,
       e.hire_date, e.active, e.created_at, e.updated_at
FROM employees e
JOIN departments d ON d.id = e.department_id`

func scanEmployee(sc interface{ Scan(...any) error }) (Employee, error) {
	var e Employee
	err := sc.Scan(&e.ID, &e.FirstName, &e.LastName, &e.Email, &e.DepartmentID, &e.DepartmentName, &e.Title,
		&e.PayType, &e.AnnualSalaryCents, &e.HourlyRateCents, &e.PensionOptIn, &e.OtherDeductionCents,
		&e.HireDate, &e.Active, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

// EmployeeFilter drives the employee list screen and API.
type EmployeeFilter struct {
	Query        string
	DepartmentID int64
	Status       string // "", "active", "inactive"
	Sort         string // name, department, title, hire_date, email
	Desc         bool
	Page         int
	PerPage      int
}

var employeeSorts = map[string]string{
	"name":       "e.last_name %[1]s, e.first_name %[1]s",
	"department": "d.name %[1]s, e.last_name ASC",
	"title":      "e.title %[1]s, e.last_name ASC",
	"hire_date":  "e.hire_date %[1]s",
	"email":      "e.email %[1]s",
}

// ValidSort reports whether the given column can be sorted on.
func ValidSort(col string) bool {
	_, ok := employeeSorts[col]
	return ok
}

type EmployeePage struct {
	Items []Employee `json:"items"`
	Page
}

func (s *Store) ListEmployees(ctx context.Context, f EmployeeFilter) (EmployeePage, error) {
	where := []string{"1 = 1"}
	var args []any
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		where = append(where, "(e.first_name || ' ' || e.last_name LIKE ? OR e.email LIKE ? OR e.title LIKE ?)")
		args = append(args, like, like, like)
	}
	if f.DepartmentID > 0 {
		where = append(where, "e.department_id = ?")
		args = append(args, f.DepartmentID)
	}
	switch f.Status {
	case "active":
		where = append(where, "e.active = 1")
	case "inactive":
		where = append(where, "e.active = 0")
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var out EmployeePage
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM employees e JOIN departments d ON d.id = e.department_id`+whereSQL, args...).Scan(&out.Total); err != nil {
		return out, err
	}

	if f.PerPage <= 0 || f.PerPage > 100 {
		f.PerPage = 10
	}
	pages := out.Total / f.PerPage
	if pages < 1 {
		pages = 1
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Page > pages {
		f.Page = pages
	}
	out.Page = Page{Page: f.Page, PerPage: f.PerPage, Total: out.Total, Pages: pages}

	sortExpr, ok := employeeSorts[f.Sort]
	if !ok {
		sortExpr = employeeSorts["name"]
	}
	dir := "ASC"
	if f.Desc {
		dir = "DESC"
	}
	query := employeeSelect + whereSQL + " ORDER BY " + fmt.Sprintf(sortExpr, dir) + ", e.id LIMIT ? OFFSET ?"
	rows, err := s.db.QueryContext(ctx, query, append(args, out.PerPage, out.Offset())...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, e)
	}
	return out, rows.Err()
}

func (s *Store) GetEmployee(ctx context.Context, id int64) (Employee, error) {
	e, err := scanEmployee(s.db.QueryRowContext(ctx, employeeSelect+` WHERE e.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// ActiveEmployees returns every active employee ordered by name, optionally
// restricted to a department (0 = all).
func (s *Store) ActiveEmployees(ctx context.Context, departmentID int64) ([]Employee, error) {
	q := employeeSelect + ` WHERE e.active = 1`
	var args []any
	if departmentID > 0 {
		q += ` AND e.department_id = ?`
		args = append(args, departmentID)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY e.last_name, e.first_name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Employee
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EmployeeInput is the raw form/API input for creating or editing an employee.
type EmployeeInput struct {
	FirstName      string `json:"first_name"`
	LastName       string `json:"last_name"`
	Email          string `json:"email"`
	DepartmentID   int64  `json:"department_id"`
	Title          string `json:"title"`
	PayType        string `json:"pay_type"`
	Amount         string `json:"amount"`
	OtherDeduction string `json:"other_deduction"`
	PensionOptIn   bool   `json:"pension_opt_in"`
	HireDate       string `json:"hire_date"`

	amountCents int64
	otherCents  int64
}

// InputFromEmployee pre-fills an edit form.
func InputFromEmployee(e Employee) EmployeeInput {
	return EmployeeInput{
		FirstName: e.FirstName, LastName: e.LastName, Email: e.Email, DepartmentID: e.DepartmentID,
		Title: e.Title, PayType: e.PayType, Amount: payroll.FormatDecimal(e.PayAmountCents()),
		OtherDeduction: payroll.FormatDecimal(e.OtherDeductionCents), PensionOptIn: e.PensionOptIn,
		HireDate: e.HireDate,
	}
}

// Validate checks field level rules. Uniqueness is checked separately
// against the database.
func (in *EmployeeInput) Validate() FieldErrors {
	errs := FieldErrors{}
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Title = strings.TrimSpace(in.Title)
	in.HireDate = strings.TrimSpace(in.HireDate)

	if in.FirstName == "" {
		errs.Add("first_name", "First name is required.")
	}
	if in.LastName == "" {
		errs.Add("last_name", "Last name is required.")
	}
	if in.Email == "" {
		errs.Add("email", "Email is required.")
	} else if !ValidEmail(in.Email) {
		errs.Add("email", "Enter a valid email address.")
	}
	if in.DepartmentID <= 0 {
		errs.Add("department_id", "Select a department.")
	}
	switch in.PayType {
	case string(payroll.Salaried), string(payroll.Hourly):
	default:
		errs.Add("pay_type", "Select a pay type.")
	}
	label := "Salary"
	if in.PayType == string(payroll.Hourly) {
		label = "Hourly rate"
	}
	if strings.TrimSpace(in.Amount) == "" {
		errs.Add("amount", label+" is required.")
	} else if v, err := payroll.ParseDecimal(in.Amount); err != nil {
		errs.Add("amount", label+" must be a number with at most 2 decimals.")
	} else if v <= 0 {
		errs.Add("amount", label+" must be greater than 0.")
	} else {
		in.amountCents = v
	}
	if strings.TrimSpace(in.OtherDeduction) != "" {
		v, err := payroll.ParseDecimal(in.OtherDeduction)
		if err != nil || v < 0 {
			errs.Add("other_deduction", "Other deductions must be 0 or a positive amount.")
		} else {
			in.otherCents = v
		}
	}
	if in.HireDate == "" {
		errs.Add("hire_date", "Hire date is required.")
	} else if _, ok := validDate(in.HireDate); !ok {
		errs.Add("hire_date", "Hire date must be a valid date.")
	}
	return errs
}

func (in EmployeeInput) salaryAndRate() (annual, hourly int64) {
	if in.PayType == string(payroll.Hourly) {
		return 0, in.amountCents
	}
	return in.amountCents, 0
}

func (s *Store) EmailTaken(ctx context.Context, email string, excludeID int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM employees WHERE email = ? COLLATE NOCASE AND id <> ?`, email, excludeID).Scan(&n)
	return n > 0, err
}

// CreateEmployee inserts a validated employee and records the starting salary.
func (s *Store) CreateEmployee(ctx context.Context, in EmployeeInput) (int64, error) {
	annual, hourly := in.salaryAndRate()
	now := s.timestamp()
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
INSERT INTO employees (first_name, last_name, email, department_id, title, pay_type, annual_salary_cents,
                       hourly_rate_cents, pension_opt_in, other_deduction_cents, hire_date, active, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			in.FirstName, in.LastName, in.Email, in.DepartmentID, in.Title, in.PayType, annual, hourly,
			boolInt(in.PensionOptIn), in.otherCents, in.HireDate, now, now)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		_, err = tx.ExecContext(ctx, `INSERT INTO salary_history (employee_id, effective_date, pay_type, amount_cents, reason, created_at)
VALUES (?, ?, ?, ?, 'Starting salary', ?)`, id, in.HireDate, in.PayType, in.amountCents, now)
		return err
	})
	return id, err
}

// UpdateEmployee saves changes. A change of pay type or amount is recorded in
// the salary history as an adjustment effective today.
func (s *Store) UpdateEmployee(ctx context.Context, id int64, in EmployeeInput) error {
	cur, err := s.GetEmployee(ctx, id)
	if err != nil {
		return err
	}
	annual, hourly := in.salaryAndRate()
	now := s.timestamp()
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
UPDATE employees SET first_name = ?, last_name = ?, email = ?, department_id = ?, title = ?, pay_type = ?,
       annual_salary_cents = ?, hourly_rate_cents = ?, pension_opt_in = ?, other_deduction_cents = ?,
       hire_date = ?, updated_at = ?
WHERE id = ?`,
			in.FirstName, in.LastName, in.Email, in.DepartmentID, in.Title, in.PayType, annual, hourly,
			boolInt(in.PensionOptIn), in.otherCents, in.HireDate, now, id)
		if err != nil {
			return err
		}
		if cur.PayType != in.PayType || cur.PayAmountCents() != in.amountCents {
			_, err = tx.ExecContext(ctx, `INSERT INTO salary_history (employee_id, effective_date, pay_type, amount_cents, reason, created_at)
VALUES (?, ?, ?, ?, 'Adjustment', ?)`, id, s.now().Format(DateLayout), in.PayType, in.amountCents, now)
		}
		return err
	})
}

func (s *Store) SetEmployeeActive(ctx context.Context, id int64, active bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE employees SET active = ?, updated_at = ? WHERE id = ?`, boolInt(active), s.timestamp(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
