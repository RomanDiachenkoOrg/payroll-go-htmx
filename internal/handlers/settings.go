package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

// bracketRow is the editable representation of a tax bracket.
type bracketRow struct {
	Lower, Upper, Rate string
}

type ratesForm struct {
	Brackets []bracketRow
	Social   string
	Pension  string
}

func ratesToForm(r payroll.Rates) ratesForm {
	f := ratesForm{Social: payroll.FormatPercent(r.SocialBP), Pension: payroll.FormatPercent(r.PensionBP)}
	for _, b := range r.Brackets {
		row := bracketRow{Lower: payroll.FormatDecimal(b.LowerCents), Rate: payroll.FormatPercent(b.RateBP)}
		if b.UpperCents > 0 {
			row.Upper = payroll.FormatDecimal(b.UpperCents)
		}
		f.Brackets = append(f.Brackets, row)
	}
	return f
}

func (a *App) settingsRates(w http.ResponseWriter, r *http.Request) {
	rates, err := a.store.Rates(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.renderRates(w, r, http.StatusOK, ratesToForm(rates), nil, "")
}

func (a *App) renderRates(w http.ResponseWriter, r *http.Request, status int, f ratesForm, errs store.FieldErrors, formErr string) {
	types, err := a.store.DeductionTypes(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs == nil {
		errs = store.FieldErrors{}
	}
	a.render(w, r, status, "settings_rates", M{
		"Title": "Settings", "Form": f, "Errors": errs, "FormError": formErr, "DeductionTypes": types,
	})
}

func parsePercent(s string) (int64, bool) {
	v, err := payroll.ParseDecimal(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	return v, err == nil && v >= 0 && v <= 10000
}

func (a *App) settingsSaveRates(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	n, _ := strconv.Atoi(r.FormValue("bracket_count"))
	if n < 1 || n > 10 {
		n = 1
	}
	f := ratesForm{Social: r.FormValue("social"), Pension: r.FormValue("pension")}
	errs := store.FieldErrors{}
	var rates payroll.Rates
	for i := 0; i < n; i++ {
		row := bracketRow{
			Lower: r.FormValue(fmt.Sprintf("lower_%d", i)),
			Upper: r.FormValue(fmt.Sprintf("upper_%d", i)),
			Rate:  r.FormValue(fmt.Sprintf("rate_%d", i)),
		}
		f.Brackets = append(f.Brackets, row)
		var b payroll.Bracket
		var err error
		if b.LowerCents, err = payroll.ParseDecimal(row.Lower); err != nil || b.LowerCents < 0 {
			errs.Add(fmt.Sprintf("lower_%d", i), "Enter a valid amount.")
		}
		if strings.TrimSpace(row.Upper) != "" {
			if b.UpperCents, err = payroll.ParseDecimal(row.Upper); err != nil || b.UpperCents <= 0 {
				errs.Add(fmt.Sprintf("upper_%d", i), "Enter a valid amount or leave empty.")
			}
		}
		var ok bool
		if b.RateBP, ok = parsePercent(row.Rate); !ok {
			errs.Add(fmt.Sprintf("rate_%d", i), "Rate must be between 0 and 100.")
		}
		rates.Brackets = append(rates.Brackets, b)
	}
	var ok bool
	if rates.SocialBP, ok = parsePercent(f.Social); !ok {
		errs.Add("social", "Rate must be between 0 and 100.")
	}
	if rates.PensionBP, ok = parsePercent(f.Pension); !ok {
		errs.Add("pension", "Rate must be between 0 and 100.")
	}
	if errs.Any() {
		a.renderRates(w, r, http.StatusUnprocessableEntity, f, errs, "")
		return
	}
	if err := payroll.ValidateBrackets(rates.Brackets); err != nil {
		a.renderRates(w, r, http.StatusUnprocessableEntity, f, errs, strings.ToUpper(err.Error()[:1])+err.Error()[1:]+".")
		return
	}
	if err := a.store.SaveRates(r.Context(), rates); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "settings.updated", "settings", 0, fmt.Sprintf("%d tax brackets, social %s%%, pension %s%%", len(rates.Brackets), f.Social, f.Pension))
	a.flash(w, "success", "Rates saved. They apply to the next calculation.")
	a.redirect(w, r, "/settings")
}

func (a *App) settingsUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.store.ListUsers(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "settings_users", M{"Title": "Users", "Users": users})
}

func (a *App) settingsToggleUser(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(r)
	if !ok {
		a.notFound(w, r)
		return
	}
	u, err := a.store.GetUser(r.Context(), id)
	if a.handleStoreErr(w, r, err) {
		return
	}
	if u.ID == currentUser(r).ID {
		a.flash(w, "error", "You cannot disable your own account.")
		a.redirect(w, r, "/settings/users")
		return
	}
	if err := a.store.SetUserActive(r.Context(), u.ID, !u.Active); err != nil {
		a.serverError(w, r, err)
		return
	}
	action := "user.disabled"
	if !u.Active {
		action = "user.enabled"
	}
	a.audit(r, action, "user", u.ID, u.Email)
	a.flash(w, "success", "User "+u.Email+" updated.")
	a.redirect(w, r, "/settings/users")
}

func (a *App) settingsAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.AuditFilter{Action: q.Get("action"), Entity: q.Get("entity"), Actor: q.Get("actor"), Limit: 200}
	entries, err := a.store.ListAudit(r.Context(), f)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	actions, entities, err := a.store.AuditFacets(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := M{"Title": "Audit log", "Entries": entries, "Filter": f, "Actions": actions, "Entities": entities}
	if isHTMX(r) && r.Header.Get("HX-Target") == "audit-results" {
		a.renderBlock(w, r, http.StatusOK, "settings_audit", "audit-results", data)
		return
	}
	a.render(w, r, http.StatusOK, "settings_audit", data)
}
