package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

// timesheetScope restricts the list to what the user is allowed to see.
func timesheetScope(u *store.User, f *store.TimesheetFilter) {
	switch u.Role {
	case store.RoleEmployee:
		f.EmployeeID = u.EmployeeID
		if f.EmployeeID == 0 {
			f.EmployeeID = -1
		}
	case store.RoleManager:
		f.DepartmentID = u.DepartmentID
	}
}

func canViewTimesheet(u *store.User, t store.Timesheet) bool {
	return u.IsAdmin() || u.EmployeeID == t.EmployeeID || (u.IsManager() && u.DepartmentID == t.DepartmentID)
}

func canEditTimesheet(u *store.User, t store.Timesheet) bool {
	return t.Editable() && (u.IsAdmin() || u.EmployeeID == t.EmployeeID)
}

func canDecideTimesheet(u *store.User, t store.Timesheet) bool {
	if !t.Decidable() || !u.CanApprove(t.DepartmentID) {
		return false
	}
	// Managers cannot approve their own hours.
	return u.IsAdmin() || u.EmployeeID != t.EmployeeID
}

func (a *App) timesheetList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	f := store.TimesheetFilter{Status: r.URL.Query().Get("status")}
	valid := f.Status == ""
	for _, s := range store.TimesheetStatuses {
		valid = valid || s == f.Status
	}
	if !valid {
		f.Status = ""
	}
	if u.IsAdmin() {
		f.DepartmentID, _ = strconv.ParseInt(r.URL.Query().Get("department"), 10, 64)
	}
	timesheetScope(u, &f)
	sheets, err := a.store.ListTimesheets(r.Context(), f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := M{
		"Title":      "Timesheets",
		"Timesheets": sheets,
		"Filter":     f,
		"Statuses":   store.TimesheetStatuses,
	}
	if u.IsAdmin() {
		depts, err := a.store.ListDepartments(r.Context())
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Departments"] = depts
	}
	if isHTMX(r) && r.Header.Get("HX-Target") == "timesheet-results" {
		a.renderBlock(w, r, http.StatusOK, "timesheets", "timesheet-results", data)
		return
	}
	a.render(w, r, http.StatusOK, "timesheets", data)
}

func (a *App) timesheetFormPage(w http.ResponseWriter, r *http.Request, status int, t *store.Timesheet, in store.TimesheetInput, errs store.FieldErrors) {
	u := currentUser(r)
	if errs == nil {
		errs = store.FieldErrors{}
	}
	data := M{"Form": in, "Errors": errs, "Timesheet": t, "DayNames": store.DayNames}
	if t == nil {
		data["Title"] = "New timesheet"
		data["Action"] = "/timesheets"
	} else {
		data["Title"] = "Timesheet " + t.EmployeeName
		data["Action"] = fmt.Sprintf("/timesheets/%d", t.ID)
	}
	if u.IsAdmin() && t == nil {
		emps, err := a.store.ActiveEmployees(r.Context(), 0)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Employees"] = emps
	}
	a.render(w, r, status, "timesheet_form", data)
}

func (a *App) timesheetNew(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !u.IsAdmin() && u.EmployeeID == 0 {
		a.forbidden(w, r)
		return
	}
	in := store.TimesheetInput{
		EmployeeID: u.EmployeeID,
		WeekStart:  payroll.WeekStart(a.now()).Format(store.DateLayout),
	}
	a.timesheetFormPage(w, r, http.StatusOK, nil, in, nil)
}

func timesheetInputFromForm(r *http.Request) store.TimesheetInput {
	in := store.TimesheetInput{
		EmployeeID: formInt(r, "employee_id"),
		WeekStart:  r.FormValue("week_start"),
	}
	for i := range in.Hours {
		in.Hours[i] = r.FormValue("hours_" + strconv.Itoa(i))
	}
	return in
}

func (a *App) timesheetCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	in := timesheetInputFromForm(r)
	if !u.IsAdmin() {
		in.EmployeeID = u.EmployeeID
	}
	if in.EmployeeID == 0 {
		a.forbidden(w, r)
		return
	}
	errs := in.Validate()
	if errs.Any() {
		a.timesheetFormPage(w, r, http.StatusUnprocessableEntity, nil, in, errs)
		return
	}
	id, err := a.store.CreateTimesheet(r.Context(), in)
	if errors.Is(err, store.ErrDuplicateWeek) {
		errs.Add("week_start", "A timesheet for this week already exists.")
		a.timesheetFormPage(w, r, http.StatusUnprocessableEntity, nil, in, errs)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "timesheet.created", "timesheet", id, "week of "+in.WeekStart)
	if r.FormValue("submit") == "1" {
		if err := a.store.SubmitTimesheet(r.Context(), id); err == nil {
			a.audit(r, "timesheet.submitted", "timesheet", id, "week of "+in.WeekStart)
			a.flash(w, "success", "Timesheet submitted for approval.")
			a.redirect(w, r, fmt.Sprintf("/timesheets/%d", id))
			return
		}
	}
	a.flash(w, "success", "Timesheet saved as draft.")
	a.redirect(w, r, fmt.Sprintf("/timesheets/%d", id))
}

func (a *App) loadTimesheet(w http.ResponseWriter, r *http.Request) (store.Timesheet, bool) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return store.Timesheet{}, false
	}
	t, err := a.store.GetTimesheet(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return t, false
	}
	if !canViewTimesheet(currentUser(r), t) {
		a.forbidden(w, r)
		return t, false
	}
	return t, true
}

func (a *App) timesheetShow(w http.ResponseWriter, r *http.Request) {
	t, ok := a.loadTimesheet(w, r)
	if !ok {
		return
	}
	u := currentUser(r)
	if canEditTimesheet(u, t) {
		a.timesheetFormPage(w, r, http.StatusOK, &t, store.InputFromTimesheet(t), nil)
		return
	}
	a.render(w, r, http.StatusOK, "timesheet_show", M{
		"Title":     "Timesheet " + t.EmployeeName,
		"Timesheet": t,
		"CanDecide": canDecideTimesheet(u, t),
	})
}

func (a *App) timesheetUpdate(w http.ResponseWriter, r *http.Request) {
	t, ok := a.loadTimesheet(w, r)
	if !ok {
		return
	}
	if !canEditTimesheet(currentUser(r), t) {
		a.flash(w, "error", "This timesheet can no longer be edited.")
		a.redirect(w, r, fmt.Sprintf("/timesheets/%d", t.ID))
		return
	}
	in := timesheetInputFromForm(r)
	in.EmployeeID = t.EmployeeID
	in.WeekStart = t.WeekStart
	errs := in.Validate()
	if errs.Any() {
		a.timesheetFormPage(w, r, http.StatusUnprocessableEntity, &t, in, errs)
		return
	}
	if err := a.store.UpdateTimesheet(r.Context(), t.ID, in); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "timesheet.updated", "timesheet", t.ID, "week of "+t.WeekStart)
	if r.FormValue("submit") == "1" {
		a.timesheetSubmit(w, r)
		return
	}
	a.flash(w, "success", "Timesheet saved.")
	a.redirect(w, r, fmt.Sprintf("/timesheets/%d", t.ID))
}

func (a *App) timesheetSubmit(w http.ResponseWriter, r *http.Request) {
	t, ok := a.loadTimesheet(w, r)
	if !ok {
		return
	}
	u := currentUser(r)
	if !u.IsAdmin() && u.EmployeeID != t.EmployeeID {
		a.forbidden(w, r)
		return
	}
	err := a.store.SubmitTimesheet(r.Context(), t.ID)
	switch {
	case errors.Is(err, store.ErrEmptyTimesheet):
		a.flash(w, "error", "Enter your hours before submitting.")
	case errors.Is(err, store.ErrInvalidState):
		a.flash(w, "error", "Only draft timesheets can be submitted.")
	case err != nil:
		a.serverError(w, r, err)
		return
	default:
		a.audit(r, "timesheet.submitted", "timesheet", t.ID, "week of "+t.WeekStart)
		a.flash(w, "success", "Timesheet submitted for approval.")
	}
	a.redirect(w, r, fmt.Sprintf("/timesheets/%d", t.ID))
}

func (a *App) timesheetApprove(w http.ResponseWriter, r *http.Request) {
	a.decideTimesheet(w, r, true)
}

func (a *App) timesheetReject(w http.ResponseWriter, r *http.Request) {
	a.decideTimesheet(w, r, false)
}

func (a *App) decideTimesheet(w http.ResponseWriter, r *http.Request, approve bool) {
	t, ok := a.loadTimesheet(w, r)
	if !ok {
		return
	}
	u := currentUser(r)
	if !canDecideTimesheet(u, t) {
		if t.Decidable() {
			a.forbidden(w, r)
			return
		}
		a.flash(w, "error", "This timesheet is not waiting for approval.")
		a.redirect(w, r, fmt.Sprintf("/timesheets/%d", t.ID))
		return
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	if !approve && reason == "" {
		a.flash(w, "error", "Please give a reason when rejecting a timesheet.")
		a.redirect(w, r, fmt.Sprintf("/timesheets/%d", t.ID))
		return
	}
	if err := a.store.DecideTimesheet(r.Context(), t.ID, approve, reason, u.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	detail := fmt.Sprintf("%s week of %s", t.EmployeeName, t.WeekStart)
	if approve {
		a.audit(r, "timesheet.approved", "timesheet", t.ID, detail)
		a.flash(w, "success", "Timesheet approved.")
	} else {
		a.audit(r, "timesheet.rejected", "timesheet", t.ID, detail+": "+reason)
		a.flash(w, "success", "Timesheet rejected.")
	}
	back := r.FormValue("back")
	if back != "/timesheets?status=submitted" {
		back = fmt.Sprintf("/timesheets/%d", t.ID)
	}
	a.redirect(w, r, back)
}
