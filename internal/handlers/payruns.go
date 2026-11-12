package handlers

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func (a *App) payRunList(w http.ResponseWriter, r *http.Request) {
	a.renderPayRuns(w, r, http.StatusOK, store.PayRunInput{Month: a.now().Format("2006-01")}, nil)
}

func (a *App) renderPayRuns(w http.ResponseWriter, r *http.Request, status int, in store.PayRunInput, errs store.FieldErrors) {
	runs, err := a.store.ListPayRuns(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs == nil {
		errs = store.FieldErrors{}
	}
	a.render(w, r, status, "payruns", M{"Title": "Pay runs", "Runs": runs, "Form": in, "Errors": errs})
}

func (a *App) payRunCreate(w http.ResponseWriter, r *http.Request) {
	in := store.PayRunInput{Month: r.FormValue("month"), PayDate: r.FormValue("pay_date")}
	period, errs := in.Validate()
	if errs.Any() {
		a.renderPayRuns(w, r, http.StatusUnprocessableEntity, in, errs)
		return
	}
	id, err := a.store.CreatePayRun(r.Context(), period, in.PayDate)
	if errors.Is(err, store.ErrDuplicatePeriod) {
		errs.Add("month", "A pay run for "+period.Label()+" already exists.")
		a.renderPayRuns(w, r, http.StatusUnprocessableEntity, in, errs)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "payrun.created", "pay_run", id, period.Label())
	a.flash(w, "success", "Pay run for "+period.Label()+" created.")
	a.redirect(w, r, fmt.Sprintf("/payruns/%d", id))
}

func (a *App) loadPayRun(w http.ResponseWriter, r *http.Request) (store.PayRun, bool) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return store.PayRun{}, false
	}
	run, err := a.store.GetPayRun(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return run, false
	}
	return run, true
}

type runTotals struct {
	Gross, Tax, Social, Pension, Other, Net int64
}

func sumPayslips(slips []store.Payslip) runTotals {
	var t runTotals
	for _, s := range slips {
		t.Gross += s.GrossCents
		t.Tax += s.TaxCents
		t.Social += s.SocialCents
		t.Pension += s.PensionCents
		t.Other += s.OtherCents
		t.Net += s.NetCents
	}
	return t
}

func (a *App) payRunShow(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadPayRun(w, r)
	if !ok {
		return
	}
	slips, err := a.store.PayslipsForRun(r.Context(), run.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "payrun_detail", M{
		"Title":    "Pay run " + run.Label(),
		"Run":      run,
		"Payslips": slips,
		"Totals":   sumPayslips(slips),
	})
}

func (a *App) payRunCalculate(w http.ResponseWriter, r *http.Request) {
	a.payRunAction(w, r, "payrun.calculated", a.store.CalculatePayRun, "Payslips calculated.")
}

func (a *App) payRunApprove(w http.ResponseWriter, r *http.Request) {
	a.payRunAction(w, r, "payrun.approved", a.store.ApprovePayRun, "Pay run approved.")
}

func (a *App) payRunPay(w http.ResponseWriter, r *http.Request) {
	a.payRunAction(w, r, "payrun.paid", a.store.MarkPayRunPaid, "Pay run marked as paid. It is now locked.")
}

func (a *App) payRunAction(w http.ResponseWriter, r *http.Request, action string, fn func(context.Context, int64) error, okMsg string) {
	run, ok := a.loadPayRun(w, r)
	if !ok {
		return
	}
	err := fn(r.Context(), run.ID)
	switch {
	case errors.Is(err, store.ErrLocked):
		a.flash(w, "error", "This pay run has been paid and is locked.")
	case errors.Is(err, store.ErrInvalidState):
		a.flash(w, "error", "That action is not available while the pay run is "+run.Status+".")
	case err != nil:
		a.serverError(w, r, err)
		return
	default:
		a.audit(r, action, "pay_run", run.ID, run.Label())
		a.flash(w, "success", okMsg)
	}
	a.redirect(w, r, fmt.Sprintf("/payruns/%d", run.ID))
}

func (a *App) payRunExport(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadPayRun(w, r)
	if !ok {
		return
	}
	slips, err := a.store.PayslipsForRun(r.Context(), run.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payrun-%s.csv"`, run.PeriodStart[:7]))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"employee_id", "employee", "department", "pay_type", "regular_hours", "overtime_hours",
		"gross", "income_tax", "social", "pension", "other", "net"})
	for _, s := range slips {
		_ = cw.Write([]string{
			fmt.Sprint(s.EmployeeID), s.EmployeeName, s.DepartmentName, s.PayType,
			fmt.Sprintf("%.2f", s.RegularHours), fmt.Sprintf("%.2f", s.OvertimeHours),
			payroll.FormatDecimal(s.GrossCents), payroll.FormatDecimal(s.TaxCents), payroll.FormatDecimal(s.SocialCents),
			payroll.FormatDecimal(s.PensionCents), payroll.FormatDecimal(s.OtherCents), payroll.FormatDecimal(s.NetCents),
		})
	}
	cw.Flush()
}
