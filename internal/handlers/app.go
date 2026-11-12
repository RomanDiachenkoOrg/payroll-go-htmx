// Package handlers contains the HTTP layer: server rendered pages (enhanced
// with HTMX) and the JSON API under /api/v1.
package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/payroll"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
)

// M is the data passed to templates.
type M map[string]any

// App holds the dependencies of every handler.
type App struct {
	store    *store.Store
	sessions *auth.Manager
	log      *slog.Logger
	pages    map[string]*template.Template
	static   fs.FS
	now      func() time.Time
}

// Options configures a new App.
type Options struct {
	Store    *store.Store
	Sessions *auth.Manager
	Logger   *slog.Logger
	Assets   fs.FS // must contain templates/ and static/
}

func New(opts Options) (*App, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	a := &App{
		store:    opts.Store,
		sessions: opts.Sessions,
		log:      opts.Logger,
		now:      time.Now,
	}
	pages, err := parseTemplates(opts.Assets)
	if err != nil {
		return nil, err
	}
	a.pages = pages
	static, err := fs.Sub(opts.Assets, "static")
	if err != nil {
		return nil, err
	}
	a.static = static
	return a, nil
}

var templateFuncs = template.FuncMap{
	"money":   payroll.FormatUSD,
	"decimal": payroll.FormatDecimal,
	"percent": payroll.FormatPercent,
	"hours": func(h float64) string {
		return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(h, 'f', 2, 64), "0"), ".")
	},
	"date": func(s string) string {
		t, err := time.Parse(store.DateLayout, s)
		if err != nil {
			return s
		}
		return t.Format("Jan 2, 2006")
	},
	"datetime": func(s string) string {
		t, err := time.Parse(store.TimestampLayout, s)
		if err != nil {
			return s
		}
		return t.Format("Jan 2, 2006 15:04")
	},
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"barPct": func(v, max int64) int64 {
		if max <= 0 {
			return 0
		}
		return v * 100 / max
	},
	"dict": func(kv ...any) (map[string]any, error) {
		if len(kv)%2 != 0 {
			return nil, errors.New("dict expects key/value pairs")
		}
		m := make(map[string]any, len(kv)/2)
		for i := 0; i < len(kv); i += 2 {
			k, ok := kv[i].(string)
			if !ok {
				return nil, errors.New("dict keys must be strings")
			}
			m[k] = kv[i+1]
		}
		return m, nil
	},
	"add":       func(a, b int) int { return a + b },
	"hasPrefix": strings.HasPrefix,
	"navClass": func(path, prefix string) string {
		if path == prefix || (prefix != "/" && strings.HasPrefix(path, prefix)) {
			return "active"
		}
		return ""
	},
}

func parseTemplates(assets fs.FS) (map[string]*template.Template, error) {
	files, err := fs.Glob(assets, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]*template.Template, len(files))
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".html")
		t, err := template.New(name).Funcs(templateFuncs).ParseFS(assets, "templates/layout.html", "templates/partials/*.html", f)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		pages[name] = t
	}
	return pages, nil
}

func (a *App) baseData(w http.ResponseWriter, r *http.Request, data M) M {
	if data == nil {
		data = M{}
	}
	data["User"] = currentUser(r)
	data["Path"] = r.URL.Path
	if _, ok := data["Flash"]; !ok {
		data["Flash"] = a.sessions.PopFlash(w, r)
	}
	if _, ok := data["Errors"]; !ok {
		data["Errors"] = store.FieldErrors{}
	}
	return data
}

// render executes a full page using the shared layout.
func (a *App) render(w http.ResponseWriter, r *http.Request, status int, page string, data M) {
	a.execute(w, r, status, page, "layout", data)
}

// renderBlock executes a single named template from a page; used for HTMX
// partial swaps and standalone documents such as the print view.
func (a *App) renderBlock(w http.ResponseWriter, r *http.Request, status int, page, block string, data M) {
	a.execute(w, r, status, page, block, data)
}

func (a *App) execute(w http.ResponseWriter, r *http.Request, status int, page, name string, data M) {
	t, ok := a.pages[page]
	if !ok {
		a.serverError(w, r, fmt.Errorf("unknown page %q", page))
		return
	}
	data = a.baseData(w, r, data)
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
}

// redirect sends the browser elsewhere after a POST. HTMX requests get an
// HX-Redirect header instead of a 303 so the whole page is reloaded.
func (a *App) redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}

func (a *App) flash(w http.ResponseWriter, kind, msg string) {
	a.sessions.SetFlash(w, kind, msg)
}

func (a *App) audit(r *http.Request, action, entity string, id int64, details string) {
	if err := a.store.Audit(r.Context(), currentUser(r), action, entity, id, details); err != nil {
		a.log.Error("audit log write failed", "action", action, "err", err)
	}
}

func (a *App) serverError(w http.ResponseWriter, r *http.Request, err error) {
	a.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "Something went wrong. Please try again.", http.StatusInternalServerError)
}

func (a *App) errorPage(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSONError(w, status, msg)
		return
	}
	t, ok := a.pages["error"]
	if !ok {
		http.Error(w, msg, status)
		return
	}
	data := a.baseData(w, r, M{"Title": http.StatusText(status), "Status": status, "Message": msg})
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, msg, status)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (a *App) notFound(w http.ResponseWriter, r *http.Request) {
	a.errorPage(w, r, http.StatusNotFound, "The page you are looking for does not exist.")
}

func (a *App) forbidden(w http.ResponseWriter, r *http.Request) {
	a.errorPage(w, r, http.StatusForbidden, "You do not have permission to access this page.")
}

// handleStoreErr maps common store errors to responses. It returns true when
// the error was handled.
func (a *App) handleStoreErr(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	default:
		a.serverError(w, r, err)
	}
	return true
}

func idParam(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id, err == nil && id > 0
}

func formInt(r *http.Request, key string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue(key)), 10, 64)
	return v
}

func (a *App) today() string { return a.now().Format(store.DateLayout) }
