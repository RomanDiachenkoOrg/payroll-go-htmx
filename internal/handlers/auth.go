package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

type loginForm struct {
	Email string
	Next  string
}

func (a *App) loginForm(w http.ResponseWriter, r *http.Request) {
	if currentUser(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, http.StatusOK, "login", M{
		"Title": "Sign in",
		"Form":  loginForm{Next: r.URL.Query().Get("next")},
	})
}

// authenticate checks credentials and returns the user.
func (a *App) authenticate(r *http.Request, email, password string) (*store.User, error) {
	u, err := a.store.GetUserByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		auth.CheckMissingUser(password)
		return nil, auth.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if err := auth.CheckPassword(u.PasswordHash, password); err != nil {
		return nil, err
	}
	if !u.Active {
		return nil, auth.ErrInvalidCredentials
	}
	return &u, nil
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	form := loginForm{
		Email: strings.TrimSpace(r.FormValue("email")),
		Next:  r.FormValue("next"),
	}
	password := r.FormValue("password")

	errs := store.FieldErrors{}
	if form.Email == "" {
		errs.Add("email", "Email is required.")
	} else if !store.ValidEmail(form.Email) {
		errs.Add("email", "Enter a valid email address.")
	}
	if password == "" {
		errs.Add("password", "Password is required.")
	}
	if errs.Any() {
		a.render(w, r, http.StatusUnprocessableEntity, "login", M{"Title": "Sign in", "Form": form, "Errors": errs})
		return
	}

	u, err := a.authenticate(r, form.Email, password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		a.log.Warn("failed login", "email", form.Email)
		a.render(w, r, http.StatusUnauthorized, "login", M{
			"Title":      "Sign in",
			"Form":       form,
			"LoginError": "Invalid email or password.",
		})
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
	r = withUser(r, u)
	a.audit(r, "auth.login", "user", u.ID, "")
	http.Redirect(w, r, safeNext(form.Next), http.StatusSeeOther)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if u := currentUser(r); u != nil {
		a.audit(r, "auth.logout", "user", u.ID, "")
	}
	a.sessions.Destroy(w)
	a.flash(w, "info", "You have been signed out.")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
