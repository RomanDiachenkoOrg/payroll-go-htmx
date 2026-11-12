// Package seed loads the demo company into an empty database.
package seed

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/db"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

//go:embed seed.sql
var seedSQL string

// DemoPassword is the password of every demo account.
const DemoPassword = "Passw0rd!"

// dailyHours is the usual weekday schedule of each hourly employee.
var dailyHours = map[int64]float64{2: 8, 7: 8, 12: 6, 16: 7, 19: 8, 21: 8, 25: 5}

// Run seeds the database if it has no users yet. It reports whether data was loaded.
func Run(ctx context.Context, st *store.Store) (bool, error) {
	n, err := st.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	hash, err := auth.HashPassword(DemoPassword)
	if err != nil {
		return false, err
	}
	script := strings.ReplaceAll(seedSQL, "{{PASSWORD_HASH}}", hash)
	if err := db.ExecScript(ctx, st.DB(), script); err != nil {
		return false, fmt.Errorf("seed script: %w", err)
	}

	admin, err := st.GetUser(ctx, 1)
	if err != nil {
		return false, err
	}
	manager, err := st.GetUser(ctx, 2)
	if err != nil {
		return false, err
	}
	if err := seedTimesheets(ctx, st, &admin, &manager); err != nil {
		return false, fmt.Errorf("seed timesheets: %w", err)
	}
	if err := seedPayRuns(ctx, st, &admin); err != nil {
		return false, fmt.Errorf("seed pay runs: %w", err)
	}
	if err := seedAudit(ctx, st, &admin, &manager); err != nil {
		return false, fmt.Errorf("seed audit: %w", err)
	}
	return true, nil
}

func hoursFor(empID int64, week int) [7]string {
	base := dailyHours[empID]
	var h [7]float64
	for d := 0; d < 5; d++ {
		h[d] = base
	}
	switch (int(empID) + week) % 4 {
	case 0:
		h[5] = 6 // Saturday shift
	case 1:
		h[3] += 2
	}
	var out [7]string
	for i, v := range h {
		out[i] = strconv.FormatFloat(v, 'f', -1, 64)
	}
	return out
}

func seedTimesheets(ctx context.Context, st *store.Store, admin, manager *store.User) error {
	first := time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC)
	lastApproved := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	nov2 := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	nov2Status := map[int64]string{
		2: store.TimesheetSubmitted, 7: store.TimesheetSubmitted, 12: store.TimesheetSubmitted,
		16: store.TimesheetRejected, 19: store.TimesheetApproved, 21: store.TimesheetSubmitted,
		25: store.TimesheetApproved,
	}
	for _, empID := range []int64{2, 7, 12, 16, 19, 21, 25} {
		approver := admin
		if empID == 2 || empID == 7 {
			approver = manager
		}
		for w, ws := 0, first; !ws.After(nov2); w, ws = w+1, ws.AddDate(0, 0, 7) {
			in := store.TimesheetInput{EmployeeID: empID, WeekStart: ws.Format(store.DateLayout), Hours: hoursFor(empID, w)}
			if empID == 16 && ws.Equal(nov2) {
				in.Hours[4] = "0" // Friday left empty
			}
			if errs := in.Validate(); errs.Any() {
				return errs
			}
			id, err := st.CreateTimesheet(ctx, in)
			if err != nil {
				return err
			}
			status := store.TimesheetApproved
			if ws.After(lastApproved) {
				status = nov2Status[empID]
			}
			at := ws.AddDate(0, 0, 7).Add(10 * time.Hour).Format(store.TimestampLayout)
			reason := ""
			var decidedBy int64
			if status == store.TimesheetApproved || status == store.TimesheetRejected {
				decidedBy = approver.ID
			}
			if status == store.TimesheetRejected {
				reason = "Friday hours are missing, please correct and resubmit."
			}
			if err := st.SetTimesheetStatus(ctx, id, status, reason, at, decidedBy); err != nil {
				return err
			}
		}
	}

	// Current week, still being filled in by the employee.
	in := store.TimesheetInput{EmployeeID: 2, WeekStart: "2026-11-09", Hours: [7]string{"8", "7.5", "", "", "", "", ""}}
	if errs := in.Validate(); errs.Any() {
		return errs
	}
	_, err := st.CreateTimesheet(ctx, in)
	return err
}

func seedPayRuns(ctx context.Context, st *store.Store, admin *store.User) error {
	type spec struct {
		month, payDate string
		paid           bool
	}
	runs := []spec{
		{"2026-09", "2026-09-30", true},
		{"2026-10", "2026-10-30", true},
		{"2026-11", "2026-11-30", false},
	}
	for _, r := range runs {
		p, err := payroll.MonthPeriod(r.month)
		if err != nil {
			return err
		}
		id, err := st.CreatePayRun(ctx, p, r.payDate)
		if err != nil {
			return err
		}
		created := p.End.AddDate(0, 0, -10).Add(9 * time.Hour)
		if !r.paid {
			created = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
		}
		if _, err := st.DB().ExecContext(ctx, `UPDATE pay_runs SET created_at = ? WHERE id = ?`, created.Format(store.TimestampLayout), id); err != nil {
			return err
		}
		if !r.paid {
			continue
		}
		if err := st.CalculatePayRun(ctx, id); err != nil {
			return err
		}
		if err := st.ApprovePayRun(ctx, id); err != nil {
			return err
		}
		if err := st.MarkPayRunPaid(ctx, id); err != nil {
			return err
		}
		calc := created.Add(2 * time.Hour).Format(store.TimestampLayout)
		appr := created.AddDate(0, 0, 3).Format(store.TimestampLayout)
		paid := created.AddDate(0, 0, 9).Format(store.TimestampLayout)
		if _, err := st.DB().ExecContext(ctx, `UPDATE pay_runs SET calculated_at = ?, approved_at = ?, paid_at = ? WHERE id = ?`, calc, appr, paid, id); err != nil {
			return err
		}
		label := p.Label()
		_ = st.AuditAt(ctx, admin, "payrun.created", "pay_run", id, label, created.Format(store.TimestampLayout))
		_ = st.AuditAt(ctx, admin, "payrun.calculated", "pay_run", id, label, calc)
		_ = st.AuditAt(ctx, admin, "payrun.approved", "pay_run", id, label, appr)
		_ = st.AuditAt(ctx, admin, "payrun.paid", "pay_run", id, label, paid)
	}
	return nil
}

func seedAudit(ctx context.Context, st *store.Store, admin, manager *store.User) error {
	entries := []struct {
		u        *store.User
		action   string
		entity   string
		entityID int64
		details  string
		at       string
	}{
		{admin, "employee.deactivated", "employee", 22, "Isabel Fischer", "2025-12-19 16:20:00"},
		{admin, "employee.deactivated", "employee", 17, "Noah Wilson", "2026-03-31 17:05:00"},
		{admin, "employee.deactivated", "employee", 8, "Lena Novak", "2026-06-30 15:45:00"},
		{admin, "employee.created", "employee", 21, "Mateo Garcia", "2025-04-10 11:00:00"},
		{admin, "salary.raised", "employee", 3, "Alice Johnson: 118000.00 (Annual review)", "2025-03-28 14:00:00"},
		{admin, "settings.updated", "settings", 0, "Tax brackets reviewed for 2026", "2026-01-05 10:30:00"},
		{manager, "auth.login", "user", manager.ID, "", "2026-11-03 08:55:00"},
		{admin, "timesheet.rejected", "timesheet", 0, "Mia Thompson week of 2026-11-02", "2026-11-09 10:00:00"},
		{admin, "payrun.created", "pay_run", 3, "November 2026", "2026-11-02 09:00:00"},
		{admin, "auth.login", "user", admin.ID, "", "2026-11-10 08:30:00"},
	}
	for _, e := range entries {
		if err := st.AuditAt(ctx, e.u, e.action, e.entity, e.entityID, e.details, e.at); err != nil {
			return err
		}
	}
	return nil
}
