package handlers

import (
	"net/http"
	"strconv"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	if u.IsEmployee() {
		a.employeeDashboard(w, r, u)
		return
	}

	var dept int64
	if u.IsManager() {
		dept = u.DepartmentID
	}
	stats, err := a.store.Dashboard(ctx, dept)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "dashboard", M{"Title": "Dashboard", "Stats": stats})
}

func (a *App) employeeDashboard(w http.ResponseWriter, r *http.Request, u *store.User) {
	ctx := r.Context()
	emp, err := a.store.GetEmployee(ctx, u.EmployeeID)
	if a.handleStoreErr(w, r, err) {
		return
	}
	slips, err := a.store.PayslipsForEmployee(ctx, emp.ID, true)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	sheets, err := a.store.ListTimesheets(ctx, store.TimesheetFilter{EmployeeID: emp.ID, Limit: 5})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	next, err := a.store.NextPayDate(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var latest *store.Payslip
	if len(slips) > 0 {
		latest = &slips[0]
	}
	a.render(w, r, http.StatusOK, "dashboard_employee", M{
		"Title":         "My dashboard",
		"Employee":      emp,
		"LatestPayslip": latest,
		"Timesheets":    sheets,
		"NextPayDate":   next,
	})
}

// me sends users to their own employee profile.
func (a *App) me(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.EmployeeID == 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/employees/"+strconv.FormatInt(u.EmployeeID, 10), http.StatusSeeOther)
}
