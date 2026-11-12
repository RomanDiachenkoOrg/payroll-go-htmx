package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

type reportRange struct {
	From, To string // YYYY-MM
	Start    payroll.Period
	End      payroll.Period
	Error    string
}

func (a *App) parseReportRange(r *http.Request) reportRange {
	q := r.URL.Query()
	rr := reportRange{From: q.Get("from"), To: q.Get("to")}
	now := a.now()
	if rr.To == "" {
		rr.To = now.Format("2006-01")
	}
	if rr.From == "" {
		rr.From = now.AddDate(0, -5, 0).Format("2006-01")
	}
	var err error
	if rr.Start, err = payroll.MonthPeriod(rr.From); err != nil {
		rr.Error = "From must be a month (YYYY-MM)."
		return rr
	}
	if rr.End, err = payroll.MonthPeriod(rr.To); err != nil {
		rr.Error = "To must be a month (YYYY-MM)."
		return rr
	}
	if rr.End.Start.Before(rr.Start.Start) {
		rr.Error = "The end of the range must not be before the start."
	}
	return rr
}

func (a *App) reportPage(w http.ResponseWriter, r *http.Request) {
	rr := a.parseReportRange(r)
	data := M{"Title": "Reports", "Range": rr}
	if rr.Error == "" {
		rows, total, err := a.store.PayrollCostByDepartment(r.Context(), rr.Start.StartString(), rr.End.EndString())
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Rows"] = rows
		data["Total"] = total
	}
	if isHTMX(r) && r.Header.Get("HX-Target") == "report-results" {
		a.renderBlock(w, r, http.StatusOK, "reports", "report-results", data)
		return
	}
	a.render(w, r, http.StatusOK, "reports", data)
}

func (a *App) reportExport(w http.ResponseWriter, r *http.Request) {
	rr := a.parseReportRange(r)
	if rr.Error != "" {
		http.Error(w, rr.Error, http.StatusBadRequest)
		return
	}
	rows, total, err := a.store.PayrollCostByDepartment(r.Context(), rr.Start.StartString(), rr.End.EndString())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payroll-cost-%s-to-%s.csv"`, rr.From, rr.To))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"department", "employees", "gross", "income_tax", "social", "pension", "other", "net"})
	write := func(c store.DepartmentCost) {
		_ = cw.Write([]string{c.Department, strconv.Itoa(c.Employees),
			payroll.FormatDecimal(c.GrossCents), payroll.FormatDecimal(c.TaxCents), payroll.FormatDecimal(c.SocialCents),
			payroll.FormatDecimal(c.PensionCents), payroll.FormatDecimal(c.OtherCents), payroll.FormatDecimal(c.NetCents)})
	}
	for _, c := range rows {
		write(c)
	}
	write(total)
	cw.Flush()
}
