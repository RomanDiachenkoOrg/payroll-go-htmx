package handlers

import (
	"errors"
	"net/http"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func (a *App) departmentList(w http.ResponseWriter, r *http.Request) {
	a.renderDepartments(w, r, http.StatusOK, store.DepartmentInput{}, nil)
}

func (a *App) renderDepartments(w http.ResponseWriter, r *http.Request, status int, in store.DepartmentInput, errs store.FieldErrors) {
	depts, err := a.store.ListDepartments(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs == nil {
		errs = store.FieldErrors{}
	}
	a.render(w, r, status, "departments", M{"Title": "Departments", "Departments": depts, "Form": in, "Errors": errs})
}

func (a *App) validateDepartment(r *http.Request, in *store.DepartmentInput, excludeID int64) (store.FieldErrors, error) {
	errs := in.Validate()
	if in.Name != "" {
		taken, err := a.store.DepartmentNameTaken(r.Context(), in.Name, excludeID)
		if err != nil {
			return errs, err
		}
		if taken {
			errs.Add("name", "A department with this name already exists.")
		}
	}
	return errs, nil
}

func (a *App) departmentCreate(w http.ResponseWriter, r *http.Request) {
	in := store.DepartmentInput{Name: r.FormValue("name"), CostCenter: r.FormValue("cost_center")}
	errs, err := a.validateDepartment(r, &in, 0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.Any() {
		a.renderDepartments(w, r, http.StatusUnprocessableEntity, in, errs)
		return
	}
	id, err := a.store.CreateDepartment(r.Context(), in)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "department.created", "department", id, in.Name)
	a.flash(w, "success", "Department "+in.Name+" created.")
	a.redirect(w, r, "/departments")
}

func (a *App) loadDepartment(w http.ResponseWriter, r *http.Request) (store.Department, bool) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return store.Department{}, false
	}
	d, err := a.store.GetDepartment(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return d, false
	}
	return d, true
}

// departmentRow returns the read-only table row (used by "Cancel").
func (a *App) departmentRow(w http.ResponseWriter, r *http.Request) {
	d, ok := a.loadDepartment(w, r)
	if !ok {
		return
	}
	a.renderBlock(w, r, http.StatusOK, "departments", "department-row", M{"Dept": d})
}

// departmentEditRow swaps a row into an inline edit form.
func (a *App) departmentEditRow(w http.ResponseWriter, r *http.Request) {
	d, ok := a.loadDepartment(w, r)
	if !ok {
		return
	}
	in := store.DepartmentInput{Name: d.Name, CostCenter: d.CostCenter}
	a.renderBlock(w, r, http.StatusOK, "departments", "department-edit-row", M{"Dept": d, "Form": in})
}

func (a *App) departmentUpdate(w http.ResponseWriter, r *http.Request) {
	d, ok := a.loadDepartment(w, r)
	if !ok {
		return
	}
	in := store.DepartmentInput{Name: r.FormValue("name"), CostCenter: r.FormValue("cost_center")}
	errs, err := a.validateDepartment(r, &in, d.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.Any() {
		a.renderBlock(w, r, http.StatusOK, "departments", "department-edit-row", M{"Dept": d, "Form": in, "Errors": errs})
		return
	}
	if err := a.store.UpdateDepartment(r.Context(), d.ID, in); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "department.updated", "department", d.ID, in.Name)
	d, err = a.store.GetDepartment(r.Context(), d.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		a.flash(w, "success", "Department saved.")
		a.redirect(w, r, "/departments")
		return
	}
	a.renderBlock(w, r, http.StatusOK, "departments", "department-row", M{"Dept": d})
}

func (a *App) departmentDelete(w http.ResponseWriter, r *http.Request) {
	d, ok := a.loadDepartment(w, r)
	if !ok {
		return
	}
	err := a.store.DeleteDepartment(r.Context(), d.ID)
	switch {
	case errors.Is(err, store.ErrDepartmentInUse):
		a.flash(w, "error", "Cannot delete "+d.Name+": it still has active employees. Move or deactivate them first.")
	case errors.Is(err, store.ErrDepartmentHasHistory):
		a.flash(w, "error", "Cannot delete "+d.Name+": inactive employees still reference it.")
	case err != nil:
		a.serverError(w, r, err)
		return
	default:
		a.audit(r, "department.deleted", "department", d.ID, d.Name)
		a.flash(w, "success", "Department "+d.Name+" deleted.")
	}
	a.redirect(w, r, "/departments")
}
