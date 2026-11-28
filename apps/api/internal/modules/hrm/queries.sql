-- name: ListEmployees :many
SELECT
    e.id,
    e.employee_code,
    e.full_name,
    e.email,
    e.designation,
    e.base_salary_cents,
    e.hire_date,
    e.status,
    COALESCE(d.name, '') AS department_name
FROM employees e
LEFT JOIN departments d ON d.id = e.department_id
WHERE e.tenant_id = $1
ORDER BY e.created_at DESC;

-- name: CreateEmployee :one
INSERT INTO employees (tenant_id, department_id, employee_code, full_name, email, designation, base_salary_cents)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, employee_code, full_name, email, designation, base_salary_cents, hire_date, status;

-- name: ListAttendanceByDate :many
SELECT ar.id, ar.employee_id, e.full_name, ar.work_date, ar.status, ar.notes
FROM attendance_records ar
JOIN employees e ON e.id = ar.employee_id
WHERE ar.tenant_id = $1 AND ar.work_date = $2
ORDER BY e.full_name ASC;

