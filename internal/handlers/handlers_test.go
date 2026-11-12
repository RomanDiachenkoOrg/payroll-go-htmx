package handlers_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/db"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/handlers"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/seed"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/web"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	st := store.New(conn)
	if _, err := seed.Run(ctx, st); err != nil {
		t.Fatal(err)
	}
	app, err := handlers.New(handlers.Options{
		Store:    st,
		Sessions: auth.NewManager("test", time.Hour, false),
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Assets:   web.FS,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Routes())
	t.Cleanup(srv.Close)
	return srv
}

func client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func login(t *testing.T, srv *httptest.Server, c *http.Client, email string) {
	t.Helper()
	res, err := c.PostForm(srv.URL+"/login", url.Values{"email": {email}, "password": {seed.DemoPassword}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("login %s: status %d", email, res.StatusCode)
	}
}

func get(t *testing.T, c *http.Client, u string, headers ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestLoginErrors(t *testing.T) {
	srv := newServer(t)
	c := client(t)
	tests := []struct {
		name     string
		form     url.Values
		status   int
		contains string
	}{
		{"empty form", url.Values{}, http.StatusUnprocessableEntity, "Email is required."},
		{"bad email", url.Values{"email": {"nope"}, "password": {"x"}}, http.StatusUnprocessableEntity, "Enter a valid email address."},
		{"wrong password", url.Values{"email": {"admin@acme.test"}, "password": {"wrong"}}, http.StatusUnauthorized, "Invalid email or password."},
		{"unknown user", url.Values{"email": {"ghost@acme.test"}, "password": {"x"}}, http.StatusUnauthorized, "Invalid email or password."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := c.PostForm(srv.URL+"/login", tt.form)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			if res.StatusCode != tt.status || !strings.Contains(string(b), tt.contains) {
				t.Fatalf("status %d, body missing %q", res.StatusCode, tt.contains)
			}
		})
	}
}

func TestAnonymousIsRedirectedToLogin(t *testing.T) {
	srv := newServer(t)
	status, _ := get(t, client(t), srv.URL+"/employees")
	if status != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", status)
	}
	status, _ = get(t, client(t), srv.URL+"/api/v1/employees")
	if status != http.StatusUnauthorized {
		t.Fatalf("api status = %d, want 401", status)
	}
}

func TestRoleAccess(t *testing.T) {
	srv := newServer(t)
	tests := []struct {
		email string
		path  string
		want  int
	}{
		{"admin@acme.test", "/", 200},
		{"admin@acme.test", "/employees", 200},
		{"admin@acme.test", "/payruns", 200},
		{"admin@acme.test", "/payruns/1", 200},
		{"admin@acme.test", "/departments", 200},
		{"admin@acme.test", "/settings", 200},
		{"admin@acme.test", "/settings/audit", 200},
		{"admin@acme.test", "/reports", 200},
		{"admin@acme.test", "/timesheets?status=submitted", 200},
		{"manager@acme.test", "/employees", 200},
		{"manager@acme.test", "/reports", 200},
		{"manager@acme.test", "/payruns", 403},
		{"manager@acme.test", "/settings", 403},
		{"employee@acme.test", "/", 200},
		{"employee@acme.test", "/employees/2", 200},
		{"employee@acme.test", "/employees/3", 403},
		{"employee@acme.test", "/employees", 403},
		{"employee@acme.test", "/timesheets", 200},
		{"employee@acme.test", "/reports", 403},
	}
	clients := map[string]*http.Client{}
	for _, tt := range tests {
		c, ok := clients[tt.email]
		if !ok {
			c = client(t)
			login(t, srv, c, tt.email)
			clients[tt.email] = c
		}
		if status, _ := get(t, c, srv.URL+tt.path); status != tt.want {
			t.Errorf("%s GET %s = %d, want %d", tt.email, tt.path, status, tt.want)
		}
	}
}

func TestEmployeeSearchPartial(t *testing.T) {
	srv := newServer(t)
	c := client(t)
	login(t, srv, c, "admin@acme.test")
	status, body := get(t, c, srv.URL+"/employees?q=patel", "HX-Request", "true", "HX-Target", "employee-results")
	if status != 200 {
		t.Fatalf("status %d", status)
	}
	if strings.Contains(body, "<html") {
		t.Fatal("HTMX request should get a partial, not the full page")
	}
	if !strings.Contains(body, "Patel, Raj") || strings.Contains(body, "Lopez") {
		t.Fatalf("unexpected search results: %s", body)
	}
}

func TestCreateEmployeeValidation(t *testing.T) {
	srv := newServer(t)
	c := client(t)
	login(t, srv, c, "admin@acme.test")
	form := url.Values{
		"first_name": {"Kate"}, "last_name": {"Moss"}, "email": {"alice.johnson@acme.test"},
		"department_id": {"2"}, "pay_type": {"salaried"}, "amount": {"0"}, "hire_date": {"2099-01-01"},
	}
	res, err := c.PostForm(srv.URL+"/employees", form)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	body := string(b)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", res.StatusCode)
	}
	for _, msg := range []string{"Another employee already uses this email.", "Salary must be greater than 0.", "Hire date cannot be in the future."} {
		if !strings.Contains(body, msg) {
			t.Errorf("missing validation message %q", msg)
		}
	}

	form.Set("email", "kate.moss@acme.test")
	form.Set("amount", "70000")
	form.Set("hire_date", "2026-02-02")
	res, err = c.PostForm(srv.URL+"/employees", form)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/employees/") {
		t.Fatalf("create: status %d location %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestAPIHealthAndLogin(t *testing.T) {
	srv := newServer(t)
	status, body := get(t, client(t), srv.URL+"/api/v1/health")
	if status != 200 || !strings.Contains(body, `"status": "ok"`) {
		t.Fatalf("health = %d %s", status, body)
	}
	c := client(t)
	res, err := c.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"admin@acme.test","password":"Passw0rd!"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("api login = %d", res.StatusCode)
	}
	status, body = get(t, c, srv.URL+"/api/v1/payruns")
	if status != 200 || !strings.Contains(body, `"status": "paid"`) {
		t.Fatalf("payruns = %d %s", status, body)
	}
}
