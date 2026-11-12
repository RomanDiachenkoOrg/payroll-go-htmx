package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func parseEmployeeFilter(q url.Values) store.EmployeeFilter {
	f := store.EmployeeFilter{
		Query:  strings.TrimSpace(q.Get("q")),
		Status: q.Get("status"),
		Sort:   q.Get("sort"),
		Desc:   q.Get("dir") == "desc",
	}
	f.DepartmentID, _ = strconv.ParseInt(q.Get("department"), 10, 64)
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PerPage, _ = strconv.Atoi(q.Get("per_page"))
	if f.Status != "active" && f.Status != "inactive" {
		f.Status = ""
	}
	if !store.ValidSort(f.Sort) {
		f.Sort = "name"
	}
	return f
}

// employeeListURL builds a list URL that keeps the current filters.
func employeeListURL(f store.EmployeeFilter, page int, sort string, desc bool) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.DepartmentID > 0 {
		v.Set("department", strconv.FormatInt(f.DepartmentID, 10))
	}
	if f.Status != "" {
		v.Set("status", f.Status)
	}
	if sort != "" && sort != "name" {
		v.Set("sort", sort)
	}
	if desc {
		v.Set("dir", "desc")
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if len(v) == 0 {
		return "/employees"
	}
	return "/employees?" + v.Encode()
}

type pageLink struct {
	Number  int
	URL     string
	Current bool
}

type sortLink struct {
	URL    string
	Active bool
	Desc   bool
}

func (a *App) employeeList(w http.ResponseWriter, r *http.Request) {
	f := parseEmployeeFilter(r.URL.Query())
	result, err := a.store.ListEmployees(r.Context(), f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	depts, err := a.store.ListDepartments(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	sorts := map[string]sortLink{}
	for _, col := range []string{"name", "department", "title", "hire_date", "email"} {
		active := f.Sort == col
		desc := active && !f.Desc
		sorts[col] = sortLink{URL: employeeListURL(f, 1, col, desc), Active: active, Desc: active && f.Desc}
	}
	var pages []pageLink
	for i := 1; i <= result.Pages; i++ {
		pages = append(pages, pageLink{Number: i, URL: employeeListURL(f, i, f.Sort, f.Desc), Current: i == result.Page.Page})
	}
	data := M{
		"Title":       "Employees",
		"Filter":      f,
		"Result":      result,
		"Departments": depts,
		"Sorts":       sorts,
		"Pages":       pages,
		"PrevURL":     employeeListURL(f, result.Page.Page-1, f.Sort, f.Desc),
		"NextURL":     employeeListURL(f, result.Page.Page+1, f.Sort, f.Desc),
	}
	if isHTMX(r) && r.Header.Get("HX-Target") == "employee-results" {
		a.renderBlock(w, r, http.StatusOK, "employees", "employee-results", data)
		return
	}
	a.render(w, r, http.StatusOK, "employees", data)
}

func (a *App) employeeFormPage(w http.ResponseWriter, r *http.Request, status int, emp *store.Employee, in store.EmployeeInput, errs store.FieldErrors) {
	depts, err := a.store.ListDepartments(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs == nil {
		errs = store.FieldErrors{}
	}
	title := "New employee"
	action := "/employees"
	if emp != nil {
		title = "Edit " + emp.FullName()
		action = fmt.Sprintf("/employees/%d", emp.ID)
	}
	a.render(w, r, status, "employee_form", M{
		"Title":       title,
		"Employee":    emp,
		"Form":        in,
		"Errors":      errs,
		"Departments": depts,
		"Action":      action,
		"Today":       a.today(),
	})
}

func employeeInputFromForm(r *http.Request) store.EmployeeInput {
	return store.EmployeeInput{
		FirstName:      r.FormValue("first_name"),
		LastName:       r.FormValue("last_name"),
		Email:          r.FormValue("email"),
		DepartmentID:   formInt(r, "department_id"),
		Title:          r.FormValue("title"),
		PayType:        r.FormValue("pay_type"),
		Amount:         r.FormValue("amount"),
		OtherDeduction: r.FormValue("other_deduction"),
		PensionOptIn:   r.FormValue("pension_opt_in") == "on" || r.FormValue("pension_opt_in") == "true",
		HireDate:       r.FormValue("hire_date"),
	}
}

// checkEmployeeRefs validates database-backed rules: department exists and
// email is unique.
func (a *App) checkEmployeeRefs(r *http.Request, in store.EmployeeInput, excludeID int64, errs store.FieldErrors) error {
	if in.DepartmentID > 0 {
		if _, err := a.store.GetDepartment(r.Context(), in.DepartmentID); errors.Is(err, store.ErrNotFound) {
			errs.Add("department_id", "Select a department.")
		} else if err != nil {
			return err
		}
	}
	if in.Email != "" {
		taken, err := a.store.EmailTaken(r.Context(), in.Email, excludeID)
		if err != nil {
			return err
		}
		if taken {
			errs.Add("email", "Another employee already uses this email.")
		}
	}
	return nil
}

func (a *App) employeeNew(w http.ResponseWriter, r *http.Request) {
	a.employeeFormPage(w, r, http.StatusOK, nil, store.EmployeeInput{PayType: "salaried", HireDate: a.today()}, nil)
}

func (a *App) employeeCreate(w http.ResponseWriter, r *http.Request) {
	in := employeeInputFromForm(r)
	errs := in.Validate()
	if in.HireDate > a.today() {
		errs.Add("hire_date", "Hire date cannot be in the future.")
	}
	if err := a.checkEmployeeRefs(r, in, 0, errs); err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.Any() {
		a.employeeFormPage(w, r, http.StatusUnprocessableEntity, nil, in, errs)
		return
	}
	id, err := a.store.CreateEmployee(r.Context(), in)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "employee.created", "employee", id, in.FirstName+" "+in.LastName)
	a.flash(w, "success", "Employee created.")
	a.redirect(w, r, fmt.Sprintf("/employees/%d", id))
}

func (a *App) loadEmployee(w http.ResponseWriter, r *http.Request) (store.Employee, bool) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return store.Employee{}, false
	}
	emp, err := a.store.GetEmployee(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return emp, false
	}
	return emp, true
}

func (a *App) employeeEdit(w http.ResponseWriter, r *http.Request) {
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	a.employeeFormPage(w, r, http.StatusOK, &emp, store.InputFromEmployee(emp), nil)
}

func (a *App) employeeUpdate(w http.ResponseWriter, r *http.Request) {
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	in := employeeInputFromForm(r)
	errs := in.Validate()
	if err := a.checkEmployeeRefs(r, in, emp.ID, errs); err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.Any() {
		a.employeeFormPage(w, r, http.StatusUnprocessableEntity, &emp, in, errs)
		return
	}
	if err := a.store.UpdateEmployee(r.Context(), emp.ID, in); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "employee.updated", "employee", emp.ID, in.FirstName+" "+in.LastName)
	a.flash(w, "success", "Changes saved.")
	a.redirect(w, r, fmt.Sprintf("/employees/%d", emp.ID))
}

func (a *App) employeeDetail(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	own := u.EmployeeID == emp.ID
	if u.IsEmployee() && !own {
		a.forbidden(w, r)
		return
	}
	data := M{"Title": emp.FullName(), "Employee": emp, "Own": own}
	if u.IsAdmin() || own {
		history, err := a.store.SalaryHistory(r.Context(), emp.ID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		slips, err := a.store.PayslipsForEmployee(r.Context(), emp.ID, !u.IsAdmin())
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["History"] = history
		data["Payslips"] = slips
		data["ShowPay"] = true
	}
	a.render(w, r, http.StatusOK, "employee_detail", data)
}

func (a *App) employeeDeactivate(w http.ResponseWriter, r *http.Request) {
	a.setEmployeeActive(w, r, false)
}

func (a *App) employeeActivate(w http.ResponseWriter, r *http.Request) {
	a.setEmployeeActive(w, r, true)
}

func (a *App) setEmployeeActive(w http.ResponseWriter, r *http.Request, active bool) {
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	if err := a.store.SetEmployeeActive(r.Context(), emp.ID, active); err != nil {
		a.serverError(w, r, err)
		return
	}
	if active {
		a.audit(r, "employee.activated", "employee", emp.ID, emp.FullName())
		a.flash(w, "success", emp.FullName()+" has been reactivated.")
	} else {
		a.audit(r, "employee.deactivated", "employee", emp.ID, emp.FullName())
		a.flash(w, "success", emp.FullName()+" has been deactivated.")
	}
	a.redirect(w, r, fmt.Sprintf("/employees/%d", emp.ID))
}

// raiseForm returns the "add raise" modal (HTMX).
func (a *App) raiseForm(w http.ResponseWriter, r *http.Request) {
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	in := store.RaiseInput{EffectiveDate: a.now().AddDate(0, 0, 1).Format(store.DateLayout)}
	a.renderBlock(w, r, http.StatusOK, "employee_detail", "raise-modal", M{"Employee": emp, "Raise": in})
}

func (a *App) raiseCreate(w http.ResponseWriter, r *http.Request) {
	emp, ok := a.loadEmployee(w, r)
	if !ok {
		return
	}
	in := store.RaiseInput{
		EffectiveDate: r.FormValue("effective_date"),
		Amount:        r.FormValue("amount"),
		Reason:        r.FormValue("reason"),
	}
	errs := in.Validate(emp)
	if errs.Any() {
		a.renderBlock(w, r, http.StatusOK, "employee_detail", "raise-modal", M{"Employee": emp, "Raise": in, "Errors": errs})
		return
	}
	if err := a.store.AddRaise(r.Context(), emp, in); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "salary.raised", "employee", emp.ID, fmt.Sprintf("%s: %s (%s)", emp.FullName(), strings.TrimSpace(in.Amount), in.Reason))
	a.flash(w, "success", "Salary change recorded.")
	a.redirect(w, r, fmt.Sprintf("/employees/%d", emp.ID))
}

// todayUTC is used by API validation where the clock should match the store.
func todayUTC(now time.Time) string { return now.UTC().Format(store.DateLayout) }
