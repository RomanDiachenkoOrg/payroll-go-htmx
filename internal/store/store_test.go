package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/db"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/seed"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func newStore(t *testing.T, withSeed bool) *store.Store {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	st := store.New(conn)
	if withSeed {
		if _, err := seed.Run(ctx, st); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestSeedLoadsDemoCompany(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()

	depts, err := st.ListDepartments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(depts) != 5 {
		t.Fatalf("departments = %d, want 5", len(depts))
	}
	runs, err := st.ListPayRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	paid := 0
	for _, r := range runs {
		if r.Status == store.PayRunPaid {
			paid++
			if r.Employees == 0 || r.NetCents <= 0 {
				t.Errorf("paid run %s has no payslips", r.Label())
			}
		}
	}
	if paid != 2 || len(runs) != 3 {
		t.Fatalf("runs = %d (paid %d), want 3 (paid 2)", len(runs), paid)
	}
	// Running the seeder again must be a no-op.
	if again, err := seed.Run(ctx, st); err != nil || again {
		t.Fatalf("second seed run = %v, %v", again, err)
	}
}

func TestEmployeeFilters(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()
	tests := []struct {
		name      string
		filter    store.EmployeeFilter
		wantTotal int
	}{
		{"everyone", store.EmployeeFilter{PerPage: 50}, 25},
		{"active only", store.EmployeeFilter{Status: "active", PerPage: 50}, 22},
		{"inactive only", store.EmployeeFilter{Status: "inactive", PerPage: 50}, 3},
		{"search by name", store.EmployeeFilter{Query: "lopez"}, 1},
		{"search by title", store.EmployeeFilter{Query: "Warehouse"}, 3},
		{"engineering", store.EmployeeFilter{DepartmentID: 1, PerPage: 50}, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := st.ListEmployees(ctx, tt.filter)
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", page.Total, tt.wantTotal)
			}
		})
	}
}

func TestEmployeeValidation(t *testing.T) {
	valid := store.EmployeeInput{
		FirstName: "Jane", LastName: "Doe", Email: "jane@acme.test", DepartmentID: 1,
		PayType: "salaried", Amount: "50000", HireDate: "2024-01-15",
	}
	tests := []struct {
		name   string
		mutate func(*store.EmployeeInput)
		field  string
	}{
		{"missing first name", func(in *store.EmployeeInput) { in.FirstName = " " }, "first_name"},
		{"bad email", func(in *store.EmployeeInput) { in.Email = "jane.acme.test" }, "email"},
		{"zero salary", func(in *store.EmployeeInput) { in.Amount = "0" }, "amount"},
		{"negative salary", func(in *store.EmployeeInput) { in.Amount = "-100" }, "amount"},
		{"bad date", func(in *store.EmployeeInput) { in.HireDate = "15/01/2024" }, "hire_date"},
		{"no department", func(in *store.EmployeeInput) { in.DepartmentID = 0 }, "department_id"},
		{"unknown pay type", func(in *store.EmployeeInput) { in.PayType = "weekly" }, "pay_type"},
	}
	if errs := valid.Validate(); errs.Any() {
		t.Fatalf("valid input rejected: %v", errs)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := valid
			tt.mutate(&in)
			errs := in.Validate()
			if _, ok := errs[tt.field]; !ok {
				t.Fatalf("expected error on %s, got %v", tt.field, errs)
			}
		})
	}
}

func TestCreateEmployeeRecordsSalaryHistory(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()
	in := store.EmployeeInput{
		FirstName: "Jane", LastName: "Doe", Email: "jane.doe@acme.test", DepartmentID: 2,
		PayType: "hourly", Amount: "27.50", HireDate: "2026-01-05",
	}
	if errs := in.Validate(); errs.Any() {
		t.Fatal(errs)
	}
	id, err := st.CreateEmployee(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	emp, err := st.GetEmployee(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if emp.HourlyRateCents != 2750 || !emp.Active {
		t.Fatalf("unexpected employee %+v", emp)
	}
	hist, err := st.SalaryHistory(ctx, id)
	if err != nil || len(hist) != 1 || hist[0].AmountCents != 2750 {
		t.Fatalf("history = %+v, %v", hist, err)
	}
	taken, err := st.EmailTaken(ctx, "JANE.DOE@acme.test", 0)
	if err != nil || !taken {
		t.Fatalf("EmailTaken = %v, %v", taken, err)
	}
}

func TestDeleteDepartmentRules(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()
	if err := st.DeleteDepartment(ctx, 1); !errors.Is(err, store.ErrDepartmentInUse) {
		t.Fatalf("delete Engineering: err = %v, want ErrDepartmentInUse", err)
	}
	id, err := st.CreateDepartment(ctx, store.DepartmentInput{Name: "Legal"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteDepartment(ctx, id); err != nil {
		t.Fatalf("delete empty department: %v", err)
	}
	if _, err := st.GetDepartment(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("department still exists: %v", err)
	}
}

func TestTimesheetWorkflow(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()
	in := store.TimesheetInput{EmployeeID: 7, WeekStart: "2026-11-16", Hours: [7]string{"9", "9", "9", "9", "9", "", ""}}
	if errs := in.Validate(); errs.Any() {
		t.Fatal(errs)
	}
	id, err := st.CreateTimesheet(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTimesheet(ctx, in); !errors.Is(err, store.ErrDuplicateWeek) {
		t.Fatalf("duplicate week err = %v", err)
	}
	if err := st.DecideTimesheet(ctx, id, true, "", 2); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("approving a draft should fail, got %v", err)
	}
	if err := st.SubmitTimesheet(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := st.DecideTimesheet(ctx, id, false, "Wrong week", 2); err != nil {
		t.Fatal(err)
	}
	ts, err := st.GetTimesheet(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if ts.Status != store.TimesheetRejected || ts.RejectReason != "Wrong week" || ts.TotalHours != 45 || ts.Overtime() != 5 {
		t.Fatalf("unexpected timesheet %+v", ts)
	}
	if !ts.Editable() {
		t.Fatal("rejected timesheet should be editable")
	}
}

func TestTimesheetValidation(t *testing.T) {
	tests := []struct {
		name  string
		in    store.TimesheetInput
		field string
	}{
		{"not a monday", store.TimesheetInput{EmployeeID: 1, WeekStart: "2026-11-11"}, "week_start"},
		{"too many hours", store.TimesheetInput{EmployeeID: 1, WeekStart: "2026-11-09", Hours: [7]string{"25"}}, "hours_0"},
		{"negative hours", store.TimesheetInput{EmployeeID: 1, WeekStart: "2026-11-09", Hours: [7]string{"", "-1"}}, "hours_1"},
		{"not a number", store.TimesheetInput{EmployeeID: 1, WeekStart: "2026-11-09", Hours: [7]string{"", "", "eight"}}, "hours_2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := tt.in.Validate()
			if _, ok := errs[tt.field]; !ok {
				t.Fatalf("expected error on %s, got %v", tt.field, errs)
			}
		})
	}
}

func TestPayRunLifecycle(t *testing.T) {
	st := newStore(t, true)
	ctx := context.Background()
	p, _ := payroll.MonthPeriod("2026-12")
	id, err := st.CreatePayRun(ctx, p, "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePayRun(ctx, p, "2026-12-31"); !errors.Is(err, store.ErrDuplicatePeriod) {
		t.Fatalf("duplicate period err = %v", err)
	}
	if err := st.ApprovePayRun(ctx, id); !errors.Is(err, store.ErrInvalidState) {
		t.Fatalf("approve before calculate err = %v", err)
	}
	if err := st.CalculatePayRun(ctx, id); err != nil {
		t.Fatal(err)
	}
	run, _ := st.GetPayRun(ctx, id)
	if run.Status != store.PayRunCalculated || run.Employees == 0 {
		t.Fatalf("after calculate: %+v", run)
	}

	// Salaried employee: Alice Johnson, 118,000/yr with pension and 150 health.
	slips, err := st.PayslipsForEmployee(ctx, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	var dec store.Payslip
	for _, s := range slips {
		if s.PayRunID == id {
			dec = s
		}
	}
	want, _ := payroll.Calculate(payroll.Input{PayType: payroll.Salaried, AnnualSalaryCents: 11800000, PensionOptIn: true, OtherDeductionCents: 15000}, payroll.DefaultRates())
	if dec.GrossCents != want.GrossCents || dec.NetCents != want.NetCents {
		t.Fatalf("payslip gross/net = %d/%d, want %d/%d", dec.GrossCents, dec.NetCents, want.GrossCents, want.NetCents)
	}

	if err := st.ApprovePayRun(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkPayRunPaid(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := st.CalculatePayRun(ctx, id); !errors.Is(err, store.ErrLocked) {
		t.Fatalf("recalculating a paid run err = %v, want ErrLocked", err)
	}
}

func TestPayrollCostReport(t *testing.T) {
	st := newStore(t, true)
	rows, total, err := st.PayrollCostByDepartment(context.Background(), "2026-09-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	var gross int64
	for _, r := range rows {
		gross += r.GrossCents
	}
	if gross != total.GrossCents || total.NetCents >= total.GrossCents {
		t.Fatalf("totals mismatch: %+v", total)
	}
}
