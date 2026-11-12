package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

// Routes builds the HTTP router.
func (a *App) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, a.requestLogger, middleware.Recoverer, securityHeaders)

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(a.static))))
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, M{"status": "ok"}) })
	r.NotFound(a.notFound)

	admin := a.requireRole(store.RoleAdmin)
	staff := a.requireRole(store.RoleAdmin, store.RoleManager)

	r.Group(func(r chi.Router) {
		r.Use(a.loadUser)

		r.Get("/login", a.loginForm)
		r.Post("/login", a.login)
		r.Post("/logout", a.logout)

		r.Route("/api/v1", a.apiRoutes)

		r.Group(func(r chi.Router) {
			r.Use(a.requireLogin)

			r.Get("/", a.dashboard)
			r.Get("/me", a.me)

			r.Route("/employees", func(r chi.Router) {
				r.With(staff).Get("/", a.employeeList)
				r.With(admin).Get("/new", a.employeeNew)
				r.With(admin).Post("/", a.employeeCreate)
				r.Get("/{id}", a.employeeDetail)
				r.With(admin).Get("/{id}/edit", a.employeeEdit)
				r.With(admin).Post("/{id}", a.employeeUpdate)
				r.With(admin).Post("/{id}/deactivate", a.employeeDeactivate)
				r.With(admin).Post("/{id}/activate", a.employeeActivate)
				r.With(admin).Get("/{id}/raise", a.raiseForm)
				r.With(admin).Post("/{id}/raise", a.raiseCreate)
			})

			r.Route("/departments", func(r chi.Router) {
				r.Use(admin)
				r.Get("/", a.departmentList)
				r.Post("/", a.departmentCreate)
				r.Get("/{id}/row", a.departmentRow)
				r.Get("/{id}/edit", a.departmentEditRow)
				r.Post("/{id}", a.departmentUpdate)
				r.Post("/{id}/delete", a.departmentDelete)
			})

			r.Route("/timesheets", func(r chi.Router) {
				r.Get("/", a.timesheetList)
				r.Get("/new", a.timesheetNew)
				r.Post("/", a.timesheetCreate)
				r.Get("/{id}", a.timesheetShow)
				r.Post("/{id}", a.timesheetUpdate)
				r.Post("/{id}/submit", a.timesheetSubmit)
				r.With(staff).Post("/{id}/approve", a.timesheetApprove)
				r.With(staff).Post("/{id}/reject", a.timesheetReject)
			})

			r.Route("/payruns", func(r chi.Router) {
				r.Use(admin)
				r.Get("/", a.payRunList)
				r.Post("/", a.payRunCreate)
				r.Get("/{id}", a.payRunShow)
				r.Get("/{id}/export.csv", a.payRunExport)
				r.Post("/{id}/calculate", a.payRunCalculate)
				r.Post("/{id}/approve", a.payRunApprove)
				r.Post("/{id}/pay", a.payRunPay)
			})

			r.Get("/payslips/{id}", a.payslipShow)
			r.Get("/payslips/{id}/print", a.payslipPrint)
			r.Get("/payslips/{id}/csv", a.payslipCSV)

			r.With(staff).Get("/reports", a.reportPage)
			r.With(staff).Get("/reports/export.csv", a.reportExport)

			r.Route("/settings", func(r chi.Router) {
				r.Use(admin)
				r.Get("/", a.settingsRates)
				r.Post("/rates", a.settingsSaveRates)
				r.Get("/users", a.settingsUsers)
				r.Post("/users/{id}/toggle", a.settingsToggleUser)
				r.Get("/audit", a.settingsAudit)
			})
		})
	})
	return r
}
