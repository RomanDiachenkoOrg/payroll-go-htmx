package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

func (a *App) loadPayslip(w http.ResponseWriter, r *http.Request) (store.Payslip, bool) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return store.Payslip{}, false
	}
	p, err := a.store.GetPayslip(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return p, false
	}
	u := currentUser(r)
	if !u.IsAdmin() && !(u.EmployeeID == p.EmployeeID && p.Final()) {
		a.forbidden(w, r)
		return p, false
	}
	return p, true
}

func (a *App) payslipShow(w http.ResponseWriter, r *http.Request) {
	p, ok := a.loadPayslip(w, r)
	if !ok {
		return
	}
	a.render(w, r, http.StatusOK, "payslip", M{"Title": "Payslip " + p.PeriodLabel(), "Payslip": p})
}

func (a *App) payslipPrint(w http.ResponseWriter, r *http.Request) {
	p, ok := a.loadPayslip(w, r)
	if !ok {
		return
	}
	a.renderBlock(w, r, http.StatusOK, "payslip", "print", M{"Title": "Payslip " + p.PeriodLabel(), "Payslip": p})
}

func (a *App) payslipCSV(w http.ResponseWriter, r *http.Request) {
	p, ok := a.loadPayslip(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payslip-%d-%s.csv"`, p.EmployeeID, p.PeriodStart[:7]))
	cw := csv.NewWriter(w)
	rows := [][]string{
		{"field", "value"},
		{"employee", p.EmployeeName},
		{"department", p.DepartmentName},
		{"period_start", p.PeriodStart},
		{"period_end", p.PeriodEnd},
		{"pay_date", p.PayDate},
		{"pay_type", p.PayType},
		{"regular_hours", fmt.Sprintf("%.2f", p.RegularHours)},
		{"overtime_hours", fmt.Sprintf("%.2f", p.OvertimeHours)},
		{"gross", payroll.FormatDecimal(p.GrossCents)},
		{"income_tax", payroll.FormatDecimal(p.TaxCents)},
		{"social", payroll.FormatDecimal(p.SocialCents)},
		{"pension", payroll.FormatDecimal(p.PensionCents)},
		{"other", payroll.FormatDecimal(p.OtherCents)},
		{"net", payroll.FormatDecimal(p.NetCents)},
		{"currency", "USD"},
	}
	_ = cw.WriteAll(rows)
}
