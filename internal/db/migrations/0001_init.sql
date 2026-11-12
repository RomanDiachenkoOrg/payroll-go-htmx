CREATE TABLE departments (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    cost_center TEXT    NOT NULL DEFAULT '',
    created_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE employees (
    id                    INTEGER PRIMARY KEY,
    first_name            TEXT    NOT NULL,
    last_name             TEXT    NOT NULL,
    email                 TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    department_id         INTEGER NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    title                 TEXT    NOT NULL DEFAULT '',
    pay_type              TEXT    NOT NULL CHECK (pay_type IN ('salaried', 'hourly')),
    annual_salary_cents   INTEGER NOT NULL DEFAULT 0,
    hourly_rate_cents     INTEGER NOT NULL DEFAULT 0,
    pension_opt_in        INTEGER NOT NULL DEFAULT 0,
    other_deduction_cents INTEGER NOT NULL DEFAULT 0,
    hire_date             TEXT    NOT NULL,
    active                INTEGER NOT NULL DEFAULT 1,
    created_at            TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at            TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE salary_history (
    id             INTEGER PRIMARY KEY,
    employee_id    INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    effective_date TEXT    NOT NULL,
    pay_type       TEXT    NOT NULL,
    amount_cents   INTEGER NOT NULL,
    reason         TEXT    NOT NULL DEFAULT '',
    created_at     TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    password_hash TEXT    NOT NULL,
    role          TEXT    NOT NULL CHECK (role IN ('admin', 'manager', 'employee')),
    employee_id   INTEGER REFERENCES employees(id),
    department_id INTEGER REFERENCES departments(id),
    active        INTEGER NOT NULL DEFAULT 1,
    last_login_at TEXT,
    created_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE timesheets (
    id            INTEGER PRIMARY KEY,
    employee_id   INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    week_start    TEXT    NOT NULL,
    status        TEXT    NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'approved', 'rejected')),
    reject_reason TEXT,
    submitted_at  TEXT,
    decided_at    TEXT,
    decided_by    INTEGER REFERENCES users(id),
    created_at    TEXT    NOT NULL DEFAULT (datetime('now')),
    UNIQUE (employee_id, week_start)
);

CREATE TABLE timesheet_entries (
    timesheet_id INTEGER NOT NULL REFERENCES timesheets(id) ON DELETE CASCADE,
    day          INTEGER NOT NULL CHECK (day BETWEEN 0 AND 6),
    hours        REAL    NOT NULL DEFAULT 0 CHECK (hours BETWEEN 0 AND 24),
    PRIMARY KEY (timesheet_id, day)
);

CREATE TABLE pay_runs (
    id            INTEGER PRIMARY KEY,
    period_start  TEXT NOT NULL,
    period_end    TEXT NOT NULL,
    pay_date      TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'calculated', 'approved', 'paid')),
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    calculated_at TEXT,
    approved_at   TEXT,
    paid_at       TEXT,
    UNIQUE (period_start)
);

CREATE TABLE payslips (
    id             INTEGER PRIMARY KEY,
    pay_run_id     INTEGER NOT NULL REFERENCES pay_runs(id) ON DELETE CASCADE,
    employee_id    INTEGER NOT NULL REFERENCES employees(id),
    pay_type       TEXT    NOT NULL,
    regular_hours  REAL    NOT NULL DEFAULT 0,
    overtime_hours REAL    NOT NULL DEFAULT 0,
    gross_cents    INTEGER NOT NULL,
    tax_cents      INTEGER NOT NULL,
    social_cents   INTEGER NOT NULL,
    pension_cents  INTEGER NOT NULL,
    other_cents    INTEGER NOT NULL,
    net_cents      INTEGER NOT NULL,
    UNIQUE (pay_run_id, employee_id)
);

CREATE TABLE deduction_types (
    id           INTEGER PRIMARY KEY,
    code         TEXT    NOT NULL UNIQUE,
    name         TEXT    NOT NULL,
    kind         TEXT    NOT NULL CHECK (kind IN ('percent', 'fixed')),
    rate_bp      INTEGER NOT NULL DEFAULT 0,
    description  TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE tax_brackets (
    id          INTEGER PRIMARY KEY,
    lower_cents INTEGER NOT NULL,
    upper_cents INTEGER,
    rate_bp     INTEGER NOT NULL
);

CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER REFERENCES users(id),
    actor      TEXT    NOT NULL,
    action     TEXT    NOT NULL,
    entity     TEXT    NOT NULL,
    entity_id  INTEGER,
    details    TEXT    NOT NULL DEFAULT '',
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);
