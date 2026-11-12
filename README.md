# Acme Payroll (Go + HTMX)

A small payroll and HR web application for a single company: employees and
departments, weekly timesheets with approval, monthly pay runs that calculate
payslips (tax, social contribution, pension, other deductions), reports and an
audit log. Pages are rendered on the server with `html/template` and enhanced
with HTMX (live search, inline edits, modals) and a little Alpine.js. A JSON
API is available under `/api/v1`.

## Tech stack

| Layer      | Choice |
|------------|--------|
| Language   | Go 1.22 |
| HTTP       | [chi v5](https://github.com/go-chi/chi) router, `net/http` |
| Views      | `html/template`, [HTMX 1.9](https://htmx.org), [Alpine.js 3](https://alpinejs.dev) |
| Database   | SQLite via [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) (pure Go, no cgo) |
| Migrations | Plain SQL files embedded with `embed.FS`, applied on start |
| Auth       | bcrypt password hashes, signed + encrypted session cookie ([gorilla/securecookie](https://github.com/gorilla/securecookie)) |
| Tests      | `go test`, table-driven |

## Prerequisites

Either

- **Go 1.22+** (no C compiler needed), or
- **Docker 24+** with Docker Compose v2.

## Running

### With Go

```bash
go run ./cmd/server
```

### With Docker

```bash
docker compose up --build
```

Open <http://localhost:8080>. On first start the database is created
(`data/payroll.db` locally, a named volume in Docker), migrations run and demo
data is loaded automatically.

Configuration (environment variables, all optional):

| Variable        | Default           | Purpose |
|-----------------|-------------------|---------|
| `PORT`          | `8080`            | HTTP port |
| `DB_PATH`       | `data/payroll.db` | SQLite file |
| `SESSION_KEY`   | random per start  | Secret for session cookies; set it to keep sessions across restarts |
| `COOKIE_SECURE` | `false`           | Set `true` behind HTTPS |
| `SKIP_SEED`     | `false`           | Do not load demo data into an empty database |

To start over, stop the server and delete `data/` (or `docker compose down -v`).

## Demo accounts

Password for all accounts: `Passw0rd!`

| Email                | Role     | Can do |
|----------------------|----------|--------|
| `admin@acme.test`    | Admin    | Everything |
| `manager@acme.test`  | Manager (Engineering) | Approve/reject Engineering timesheets, view employees and reports |
| `employee@acme.test` | Employee (Ethan Brown, hourly) | Own profile and payslips, own timesheets |

The demo company has 5 departments, 25 employees (salaried and hourly, three
inactive), salary history, timesheets in every status, two paid pay runs
(September and October 2026) and a draft run for November 2026.

## Screens and routes

| Route | Screen | Roles |
|-------|--------|-------|
| `/login` | Sign in (validation, wrong password message) | all |
| `/` | Dashboard: headcount, last payroll, pending timesheets, next pay date, cost chart | all (employees see a personal view) |
| `/employees` | List with live search, department/status filters, sorting, pagination | admin, manager |
| `/employees/new`, `/employees/{id}/edit` | Create / edit employee | admin |
| `/employees/{id}` | Profile, salary history (add raise modal), payslips, deactivate | admin, manager, own employee |
| `/departments` | Departments with inline editing, delete protection | admin |
| `/timesheets` | Timesheets with status filter | all (scoped) |
| `/timesheets/new`, `/timesheets/{id}` | Weekly timesheet (7 days, 0-24 h), submit, approve / reject with reason | all (scoped) |
| `/payruns`, `/payruns/{id}` | Pay runs: create, calculate, review lines, approve, mark paid (locked), CSV export | admin |
| `/payslips/{id}` | Payslip breakdown, `/print` view, `/csv` export | admin, own employee |
| `/reports` | Payroll cost by department for a range of months, CSV export | admin, manager |
| `/settings` | Tax brackets and contribution rates, `/settings/users`, `/settings/audit` | admin |

### JSON API

Session cookie authentication (`POST /api/v1/auth/login` with
`{"email": "...", "password": "..."}`).

```
GET  /api/v1/health
POST /api/v1/auth/login | /api/v1/auth/logout
GET  /api/v1/me
GET  /api/v1/departments
GET  /api/v1/employees?q=&department_id=&status=&sort=&dir=&page=&per_page=
POST /api/v1/employees
GET  /api/v1/employees/{id}
GET  /api/v1/timesheets?status=   GET /api/v1/timesheets/{id}
GET  /api/v1/payruns              GET /api/v1/payruns/{id}
POST /api/v1/payruns/{id}/calculate
GET  /api/v1/payslips             (own payslips)
GET  /api/v1/reports/department-costs?from=YYYY-MM&to=YYYY-MM
```

Example:

```bash
curl -c jar.txt -H 'Content-Type: application/json' \
     -d '{"email":"admin@acme.test","password":"Passw0rd!"}' \
     http://localhost:8080/api/v1/auth/login
curl -b jar.txt 'http://localhost:8080/api/v1/employees?status=active&per_page=5'
```

## Payroll rules

- Salaried: monthly gross = annual salary / 12.
- Hourly: rate x regular hours + rate x 1.5 x overtime hours; overtime is hours above 40 in a week (approved timesheets in the period).
- Income tax (progressive, monthly gross): up to 1,000 at 0%, 1,000.01-4,000 at 15%, above 4,000 at 25%. Editable in Settings.
- Social contribution 5% of gross, pension 3% of gross for employees who opted in, plus a fixed per-employee "other" deduction (health insurance).
- Net = gross - tax - social - pension - other, rounded half-up to cents. All money is stored as integer cents.

## Project structure

```
cmd/server/            main package: config, DB, migrations, seed, HTTP server
internal/config/       environment configuration
internal/db/           SQLite connection, embedded SQL migrations
internal/seed/         demo data (seed.sql + generated timesheets / pay runs)
internal/payroll/      pure calculation rules, money helpers, periods
internal/store/        data access (one file per aggregate)
internal/auth/         bcrypt passwords, session and flash cookies
internal/handlers/     HTTP handlers (pages, HTMX partials, JSON API), middleware
web/templates/         layout, partials and page templates
web/static/            CSS and a little JavaScript
```

## Tests

```bash
go test ./...
```

Without a local Go toolchain:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.22 go test ./...
```

The suite covers the calculation rules, money parsing, sessions, the store
(against a temporary SQLite file) and HTTP flows (login, role access, HTMX
partials, validation). CI runs `go vet`, the tests and a Docker build on every
push.
