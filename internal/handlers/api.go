package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, M{"error": msg})
}

func (a *App) apiRoutes(r chi.Router) {
	staff := a.requireRole(store.RoleAdmin, store.RoleManager)
	admin := a.requireRole(store.RoleAdmin)

	r.Get("/health", a.apiHealth)
	r.Post("/auth/login", a.apiLogin)
	r.Post("/auth/logout", a.apiLogout)

	r.Group(func(r chi.Router) {
		r.Use(a.requireLogin)
		r.Get("/me", a.apiMe)
		r.With(staff).Get("/departments", a.apiDepartments)
		r.With(staff).Get("/employees", a.apiEmployees)
		r.With(admin).Post("/employees", a.apiCreateEmployee)
		r.Get("/employees/{id}", a.apiEmployee)
		r.Get("/timesheets", a.apiTimesheets)
		r.Get("/timesheets/{id}", a.apiTimesheet)
		r.With(admin).Get("/payruns", a.apiPayRuns)
		r.With(admin).Get("/payruns/{id}", a.apiPayRun)
		r.With(admin).Post("/payruns/{id}/calculate", a.apiCalculatePayRun)
		r.Get("/payslips", a.apiMyPayslips)
		r.With(staff).Get("/reports/department-costs", a.apiDepartmentCosts)
	})
}

func (a *App) apiHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.store.DB().PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, M{"status": "error", "database": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, M{"status": "ok", "database": "ok"})
}

func (a *App) apiLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	u, err := a.authenticate(r, body.Email, body.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		writeJSONError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := a.sessions.Start(w, u.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	_ = a.store.TouchLogin(r.Context(), u.ID)
	a.audit(withUser(r, u), "auth.login", "user", u.ID, "api")
	writeJSON(w, http.StatusOK, u)
}

func (a *App) apiLogout(w http.ResponseWriter, r *http.Request) {
	a.sessions.Destroy(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) apiMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r))
}

func (a *App) apiDepartments(w http.ResponseWriter, r *http.Request) {
	depts, err := a.store.ListDepartments(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, M{"items": depts})
}

func (a *App) apiEmployees(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := parseEmployeeFilter(q)
	if d := q.Get("department_id"); d != "" {
		f.DepartmentID, _ = strconv.ParseInt(d, 10, 64)
	}
	page, err := a.store.ListEmployees(r.Context(), f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if page.Items == nil {
		page.Items = []store.Employee{}
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *App) apiEmployee(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	u := currentUser(r)
	if u.IsEmployee() && u.EmployeeID != id {
		writeJSONError(w, http.StatusForbidden, "forbidden")
		return
	}
	emp, err := a.store.GetEmployee(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, emp)
}

func (a *App) apiCreateEmployee(w http.ResponseWriter, r *http.Request) {
	var in store.EmployeeInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	errs := in.Validate()
	if in.HireDate > todayUTC(a.now()) {
		errs.Add("hire_date", "Hire date cannot be in the future.")
	}
	if err := a.checkEmployeeRefs(r, in, 0, errs); err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.Any() {
		writeJSON(w, http.StatusUnprocessableEntity, M{"error": "validation failed", "fields": errs})
		return
	}
	id, err := a.store.CreateEmployee(r.Context(), in)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "employee.created", "employee", id, in.FirstName+" "+in.LastName)
	emp, err := a.store.GetEmployee(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, emp)
}

func (a *App) apiTimesheets(w http.ResponseWriter, r *http.Request) {
	f := store.TimesheetFilter{Status: r.URL.Query().Get("status")}
	timesheetScope(currentUser(r), &f)
	sheets, err := a.store.ListTimesheets(r.Context(), f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if sheets == nil {
		sheets = []store.Timesheet{}
	}
	writeJSON(w, http.StatusOK, M{"items": sheets})
}

func (a *App) apiTimesheet(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	t, err := a.store.GetTimesheet(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !canViewTimesheet(currentUser(r), t)) {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *App) apiPayRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := a.store.ListPayRuns(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, M{"items": runs})
}

func (a *App) apiPayRun(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	run, err := a.store.GetPayRun(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	slips, err := a.store.PayslipsForRun(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if slips == nil {
		slips = []store.Payslip{}
	}
	writeJSON(w, http.StatusOK, M{"pay_run": run, "payslips": slips})
}

func (a *App) apiCalculatePayRun(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	err := a.store.CalculatePayRun(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	case errors.Is(err, store.ErrLocked), errors.Is(err, store.ErrInvalidState):
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "payrun.calculated", "pay_run", id, "api")
	a.apiPayRun(w, r)
}

func (a *App) apiMyPayslips(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.EmployeeID == 0 {
		writeJSON(w, http.StatusOK, M{"items": []store.Payslip{}})
		return
	}
	slips, err := a.store.PayslipsForEmployee(r.Context(), u.EmployeeID, true)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if slips == nil {
		slips = []store.Payslip{}
	}
	writeJSON(w, http.StatusOK, M{"items": slips})
}

func (a *App) apiDepartmentCosts(w http.ResponseWriter, r *http.Request) {
	rr := a.parseReportRange(r)
	if rr.Error != "" {
		writeJSONError(w, http.StatusBadRequest, rr.Error)
		return
	}
	rows, total, err := a.store.PayrollCostByDepartment(r.Context(), rr.Start.StartString(), rr.End.EndString())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if rows == nil {
		rows = []store.DepartmentCost{}
	}
	writeJSON(w, http.StatusOK, M{"from": rr.From, "to": rr.To, "items": rows, "total": total})
}
