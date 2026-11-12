-- Reference data and demo company. Loaded once into an empty database.

INSERT INTO departments (id, name, cost_center, created_at) VALUES
    (1, 'Engineering', 'CC-100', '2016-01-04 09:00:00'),
    (2, 'Finance',     'CC-200', '2016-01-04 09:00:00'),
    (3, 'Sales',       'CC-300', '2016-01-04 09:00:00'),
    (4, 'Operations',  'CC-400', '2016-01-04 09:00:00'),
    (5, 'HR',          'CC-500', '2016-01-04 09:00:00');

INSERT INTO tax_brackets (lower_cents, upper_cents, rate_bp) VALUES
    (0,      100000, 0),
    (100000, 400000, 1500),
    (400000, NULL,   2500);

INSERT INTO deduction_types (code, name, kind, rate_bp, description) VALUES
    ('SOCIAL',  'Social contribution', 'percent', 500, 'Mandatory social security contribution on gross pay'),
    ('PENSION', 'Pension',             'percent', 300, 'Company pension plan, only for employees who opted in'),
    ('HEALTH',  'Health insurance',    'fixed',   0,   'Fixed monthly premium, amount set per employee');

INSERT INTO employees (id, first_name, last_name, email, department_id, title, pay_type, annual_salary_cents, hourly_rate_cents, pension_opt_in, other_deduction_cents, hire_date, active) VALUES
    (1,  'Maria',   'Lopez',    'maria.lopez@acme.test',     1, 'Engineering Manager',      'salaried', 13200000, 0,    1, 15000, '2018-02-05', 1),
    (2,  'Ethan',   'Brown',    'ethan.brown@acme.test',     1, 'Support Engineer',         'hourly',   0,        3250, 0, 0,     '2023-06-19', 1),
    (3,  'Alice',   'Johnson',  'alice.johnson@acme.test',   1, 'Senior Software Engineer', 'salaried', 11800000, 0,    1, 15000, '2019-03-11', 1),
    (4,  'Raj',     'Patel',    'raj.patel@acme.test',       1, 'Software Engineer',        'salaried', 9600000,  0,    1, 12000, '2021-09-01', 1),
    (5,  'Wei',     'Chen',     'wei.chen@acme.test',        1, 'DevOps Engineer',          'salaried', 10400000, 0,    0, 12000, '2020-11-16', 1),
    (6,  'Sofia',   'Rossi',    'sofia.rossi@acme.test',     1, 'Junior Developer',         'salaried', 5400000,  0,    1, 8000,  '2024-01-08', 1),
    (7,  'Tom',     'Becker',   'tom.becker@acme.test',      1, 'Contract Developer',       'hourly',   0,        5500, 0, 0,     '2025-02-03', 1),
    (8,  'Lena',    'Novak',    'lena.novak@acme.test',      1, 'Software Engineer',        'salaried', 9200000,  0,    0, 12000, '2020-05-04', 0),
    (9,  'David',   'Kim',      'david.kim@acme.test',       2, 'Financial Controller',     'salaried', 11000000, 0,    1, 15000, '2017-08-21', 1),
    (10, 'Priya',   'Shah',     'priya.shah@acme.test',      2, 'Accountant',               'salaried', 7200000,  0,    1, 12000, '2021-04-12', 1),
    (11, 'Oliver',  'Grant',    'oliver.grant@acme.test',    2, 'Payroll Specialist',       'salaried', 6100000,  0,    0, 10000, '2022-10-03', 1),
    (12, 'Hannah',  'Meyer',    'hannah.meyer@acme.test',    2, 'Accounts Clerk',           'hourly',   0,        2400, 0, 0,     '2024-07-15', 1),
    (13, 'James',   'Carter',   'james.carter@acme.test',    3, 'Sales Director',           'salaried', 12500000, 0,    1, 15000, '2016-05-30', 1),
    (14, 'Emily',   'Davis',    'emily.davis@acme.test',     3, 'Account Executive',        'salaried', 6800000,  0,    1, 10000, '2022-03-21', 1),
    (15, 'Lucas',   'Silva',    'lucas.silva@acme.test',     3, 'Account Executive',        'salaried', 6600000,  0,    0, 10000, '2023-01-09', 1),
    (16, 'Mia',     'Thompson', 'mia.thompson@acme.test',    3, 'Sales Representative',     'hourly',   0,        2200, 0, 0,     '2024-09-02', 1),
    (17, 'Noah',    'Wilson',   'noah.wilson@acme.test',     3, 'Sales Representative',     'hourly',   0,        2100, 0, 0,     '2023-05-15', 0),
    (18, 'Ava',     'Martinez', 'ava.martinez@acme.test',    4, 'Operations Manager',       'salaried', 9800000,  0,    1, 15000, '2018-10-01', 1),
    (19, 'Liam',    'O''Connor', 'liam.oconnor@acme.test',   4, 'Warehouse Lead',           'hourly',   0,        2850, 1, 6000,  '2020-02-17', 1),
    (20, 'Zoe',     'Clark',    'zoe.clark@acme.test',       4, 'Logistics Coordinator',    'salaried', 5800000,  0,    0, 8000,  '2022-06-06', 1),
    (21, 'Mateo',   'Garcia',   'mateo.garcia@acme.test',    4, 'Warehouse Associate',      'hourly',   0,        1950, 0, 0,     '2025-04-14', 1),
    (22, 'Isabel',  'Fischer',  'isabel.fischer@acme.test',  4, 'Warehouse Associate',      'hourly',   0,        1950, 0, 0,     '2021-08-23', 0),
    (23, 'Grace',   'Lee',      'grace.lee@acme.test',       5, 'HR Manager',               'salaried', 9500000,  0,    1, 15000, '2019-01-14', 1),
    (24, 'Samuel',  'Adams',    'samuel.adams@acme.test',    5, 'HR Generalist',            'salaried', 6400000,  0,    1, 10000, '2021-11-29', 1),
    (25, 'Chloe',   'Martin',   'chloe.martin@acme.test',    5, 'Recruiter',                'hourly',   0,        2600, 0, 4000,  '2025-03-10', 1);

-- Starting salaries for everybody without a recorded raise.
INSERT INTO salary_history (employee_id, effective_date, pay_type, amount_cents, reason)
SELECT id, hire_date, pay_type,
       CASE pay_type WHEN 'hourly' THEN hourly_rate_cents ELSE annual_salary_cents END,
       'Starting salary'
FROM employees WHERE id NOT IN (1, 3, 4, 9, 19);

INSERT INTO salary_history (employee_id, effective_date, pay_type, amount_cents, reason) VALUES
    (1,  '2018-02-05', 'salaried', 11000000, 'Starting salary'),
    (1,  '2021-04-01', 'salaried', 12200000, 'Promotion to Engineering Manager'),
    (1,  '2024-04-01', 'salaried', 13200000, 'Annual review'),
    (3,  '2019-03-11', 'salaried', 9800000,  'Starting salary'),
    (3,  '2022-04-01', 'salaried', 10800000, 'Promotion to Senior Software Engineer'),
    (3,  '2025-04-01', 'salaried', 11800000, 'Annual review'),
    (4,  '2021-09-01', 'salaried', 8800000,  'Starting salary'),
    (4,  '2025-04-01', 'salaried', 9600000,  'Annual review'),
    (9,  '2017-08-21', 'salaried', 9500000,  'Starting salary'),
    (9,  '2023-04-01', 'salaried', 11000000, 'Market adjustment'),
    (19, '2020-02-17', 'hourly',   2400,     'Starting salary'),
    (19, '2023-01-02', 'hourly',   2850,     'Promotion to Warehouse Lead');

INSERT INTO users (id, email, password_hash, role, employee_id, department_id, created_at) VALUES
    (1, 'admin@acme.test',    '{{PASSWORD_HASH}}', 'admin',    NULL, NULL, '2016-01-04 09:00:00'),
    (2, 'manager@acme.test',  '{{PASSWORD_HASH}}', 'manager',  1,    1,    '2018-02-05 09:00:00'),
    (3, 'employee@acme.test', '{{PASSWORD_HASH}}', 'employee', 2,    1,    '2023-06-19 09:00:00');
