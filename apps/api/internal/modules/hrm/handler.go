package hrm

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/synthetix/erp-api/internal/platform/auth"
	"github.com/synthetix/erp-api/internal/platform/db"
	"github.com/synthetix/erp-api/internal/platform/httpx"
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

// Handler exposes HTTP endpoints for departments, employees, attendance, and payroll.
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler creates an HRM module HTTP handler.
func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

// RegisterRoutes mounts tenant-scoped HRM routes.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW, tenantMW, subMW gin.HandlerFunc) {
	group := v1.Group("/hrm", authMW, tenantMW, subMW, rbac.RequireModule("hrm"))
	{
		group.GET("/departments", rbac.RequirePermission("hrm.employees.read"), h.listDepartments)
		group.POST("/departments", rbac.RequirePermission("hrm.employees.write"), h.createDepartment)
		group.GET("/employees", rbac.RequirePermission("hrm.employees.read"), h.listEmployees)
		group.POST("/employees", rbac.RequirePermission("hrm.employees.write"), h.createEmployee)
		group.GET("/attendance", rbac.RequirePermission("hrm.employees.read"), h.listAttendance)
		group.POST("/attendance", rbac.RequirePermission("hrm.attendance.write"), h.recordAttendance)
		group.GET("/payroll", rbac.RequirePermission("hrm.employees.read"), h.listPayrollRuns)
		group.POST("/payroll", rbac.RequirePermission("hrm.payroll.write"), h.runPayroll)
	}
}

type departmentDTO struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

func (h *Handler) listDepartments(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]departmentDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, code, name FROM departments WHERE tenant_id = $1 ORDER BY name ASC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d departmentDTO
			if err := rows.Scan(&d.ID, &d.Code, &d.Name); err != nil {
				return err
			}
			items = append(items, d)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch departments")
		return
	}
	httpx.OK(c, items)
}

type createDepartmentReq struct {
	Code string `json:"code" binding:"required"`
	Name string `json:"name" binding:"required"`
}

func (h *Handler) createDepartment(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createDepartmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	var out departmentDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO departments (tenant_id, code, name)
			VALUES ($1, $2, $3)
			RETURNING id, code, name
		`, tenantID, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name)).Scan(
			&out.ID, &out.Code, &out.Name,
		)
	})
	if err != nil {
		httpx.Error(c, http.StatusConflict, "create_failed", "department code may already exist")
		return
	}
	httpx.Created(c, out)
}

type employeeDTO struct {
	ID              uuid.UUID  `json:"id"`
	EmployeeCode    string     `json:"employee_code"`
	FullName        string     `json:"full_name"`
	Email           string     `json:"email"`
	Designation     string     `json:"designation"`
	DepartmentID    *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName  string     `json:"department_name"`
	BaseSalaryCents int64      `json:"base_salary_cents"`
	HireDate        string     `json:"hire_date"`
	Status          string     `json:"status"`
}

func (h *Handler) listEmployees(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]employeeDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT e.id, e.employee_code, e.full_name, e.email, e.designation,
			       e.department_id, COALESCE(d.name, ''), e.base_salary_cents,
			       to_char(e.hire_date, 'YYYY-MM-DD'), e.status
			FROM employees e
			LEFT JOIN departments d ON d.id = e.department_id
			WHERE e.tenant_id = $1
			ORDER BY e.created_at DESC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e employeeDTO
			if err := rows.Scan(
				&e.ID, &e.EmployeeCode, &e.FullName, &e.Email, &e.Designation,
				&e.DepartmentID, &e.DepartmentName, &e.BaseSalaryCents, &e.HireDate, &e.Status,
			); err != nil {
				return err
			}
			items = append(items, e)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch employees")
		return
	}
	httpx.OK(c, items)
}

type createEmployeeReq struct {
	EmployeeCode    string `json:"employee_code" binding:"required"`
	FullName        string `json:"full_name" binding:"required,min=2"`
	Email           string `json:"email" binding:"required,email"`
	Designation     string `json:"designation"`
	DepartmentID    string `json:"department_id"`
	BaseSalaryCents int64  `json:"base_salary_cents" binding:"min=0"`
}

var errEmployeeQuota = errors.New("employee quota reached")

func (h *Handler) createEmployee(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req createEmployeeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	var deptID *uuid.UUID
	if strings.TrimSpace(req.DepartmentID) != "" {
		parsed, err := uuid.Parse(req.DepartmentID)
		if err != nil {
			httpx.Error(c, http.StatusBadRequest, "invalid_department_id", "department_id must be a valid UUID")
			return
		}
		deptID = &parsed
	}

	var out employeeDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		var currentCount, maxAllowed int
		if err := tx.QueryRow(c.Request.Context(), `
			SELECT (SELECT COUNT(*) FROM employees WHERE tenant_id = $1)::int,
			       (SELECT max_employees FROM tenants WHERE id = $1)
		`, tenantID).Scan(&currentCount, &maxAllowed); err != nil {
			return err
		}
		if currentCount >= maxAllowed {
			return errEmployeeQuota
		}

		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO employees (tenant_id, department_id, employee_code, full_name, email, designation, base_salary_cents)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, employee_code, full_name, email, designation, department_id, base_salary_cents, to_char(hire_date, 'YYYY-MM-DD'), status
		`, tenantID, deptID, strings.TrimSpace(req.EmployeeCode), strings.TrimSpace(req.FullName),
			strings.ToLower(strings.TrimSpace(req.Email)), strings.TrimSpace(req.Designation), req.BaseSalaryCents).Scan(
			&out.ID, &out.EmployeeCode, &out.FullName, &out.Email, &out.Designation,
			&out.DepartmentID, &out.BaseSalaryCents, &out.HireDate, &out.Status,
		)
	})
	if err != nil {
		if errors.Is(err, errEmployeeQuota) {
			httpx.Error(c, http.StatusForbidden, "quota_exceeded", "employee limit reached for your current plan")
			return
		}
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "duplicate_employee", "employee code or email already exists")
			return
		}
		httpx.Error(c, http.StatusBadRequest, "create_failed", "could not create employee")
		return
	}
	httpx.Created(c, out)
}

type attendanceDTO struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	WorkDate     string    `json:"work_date"`
	Status       string    `json:"status"`
	Notes        string    `json:"notes"`
}

func (h *Handler) listAttendance(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	items := make([]attendanceDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT ar.id, ar.employee_id, e.full_name, to_char(ar.work_date, 'YYYY-MM-DD'), ar.status, ar.notes
			FROM attendance_records ar
			JOIN employees e ON e.id = ar.employee_id
			WHERE ar.tenant_id = $1
			ORDER BY ar.work_date DESC, e.full_name ASC
			LIMIT 200
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a attendanceDTO
			if err := rows.Scan(&a.ID, &a.EmployeeID, &a.EmployeeName, &a.WorkDate, &a.Status, &a.Notes); err != nil {
				return err
			}
			items = append(items, a)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch attendance")
		return
	}
	httpx.OK(c, items)
}

type recordAttendanceReq struct {
	EmployeeID string `json:"employee_id" binding:"required,uuid"`
	WorkDate   string `json:"work_date" binding:"required"`
	Status     string `json:"status" binding:"required,oneof=present absent late leave"`
	Notes      string `json:"notes"`
}

func (h *Handler) recordAttendance(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	var req recordAttendanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	empID, _ := uuid.Parse(req.EmployeeID)
	workDate, err := time.Parse("2006-01-02", req.WorkDate)
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid_date", "work_date must use YYYY-MM-DD format")
		return
	}

	var id uuid.UUID
	err = db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(c.Request.Context(), `
			INSERT INTO attendance_records (tenant_id, employee_id, work_date, status, notes)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tenant_id, employee_id, work_date)
			DO UPDATE SET status = EXCLUDED.status, notes = EXCLUDED.notes
			RETURNING id
		`, tenantID, empID, workDate, req.Status, strings.TrimSpace(req.Notes)).Scan(&id)
	})
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "attendance_failed", "could not record attendance")
		return
	}
	httpx.Created(c, gin.H{"id": id, "status": req.Status, "work_date": req.WorkDate})
}

type payrollRunDTO struct {
	ID              uuid.UUID `json:"id"`
	PeriodStart     string    `json:"period_start"`
	PeriodEnd       string    `json:"period_end"`
	Status          string    `json:"status"`
	TotalGrossCents int64     `json:"total_gross_cents"`
	TotalNetCents   int64     `json:"total_net_cents"`
	CreatedAt       time.Time `json:"created_at"`
}

func (h *Handler) listPayrollRuns(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	runs := make([]payrollRunDTO, 0)
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'),
			       status, total_gross_cents, total_net_cents, created_at
			FROM payroll_runs
			WHERE tenant_id = $1
			ORDER BY period_end DESC
		`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r payrollRunDTO
			if err := rows.Scan(&r.ID, &r.PeriodStart, &r.PeriodEnd, &r.Status, &r.TotalGrossCents, &r.TotalNetCents, &r.CreatedAt); err != nil {
				return err
			}
			runs = append(runs, r)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "query_failed", "failed to fetch payroll runs")
		return
	}
	httpx.OK(c, runs)
}

type runPayrollReq struct {
	PeriodStart string `json:"period_start" binding:"required"`
	PeriodEnd   string `json:"period_end" binding:"required"`
}

func (h *Handler) runPayroll(c *gin.Context) {
	tenantID, _ := auth.TenantIDFromContext(c)
	userID, _ := auth.UserIDFromContext(c)
	var req runPayrollReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	start, err1 := time.Parse("2006-01-02", req.PeriodStart)
	end, err2 := time.Parse("2006-01-02", req.PeriodEnd)
	if err1 != nil || err2 != nil || end.Before(start) {
		httpx.Error(c, http.StatusBadRequest, "invalid_period", "period_start and period_end must be valid YYYY-MM-DD dates")
		return
	}

	var run payrollRunDTO
	err := db.WithTenantTx(c.Request.Context(), h.pool, tenantID, func(tx pgx.Tx) error {
		type empSalary struct {
			id     uuid.UUID
			salary int64
		}
		rows, err := tx.Query(c.Request.Context(), `
			SELECT id, base_salary_cents
			FROM employees
			WHERE tenant_id = $1 AND status = 'active'
		`, tenantID)
		if err != nil {
			return err
		}
		var emps []empSalary
		var totalGross int64
		for rows.Next() {
			var es empSalary
			if err := rows.Scan(&es.id, &es.salary); err != nil {
				rows.Close()
				return err
			}
			emps = append(emps, es)
			totalGross += es.salary
		}
		rows.Close()

		if err := tx.QueryRow(c.Request.Context(), `
			INSERT INTO payroll_runs (tenant_id, period_start, period_end, status, total_gross_cents, total_net_cents, created_by)
			VALUES ($1, $2, $3, 'approved', $4, $4, $5)
			RETURNING id, to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'),
			          status, total_gross_cents, total_net_cents, created_at
		`, tenantID, start, end, totalGross, userID).Scan(
			&run.ID, &run.PeriodStart, &run.PeriodEnd, &run.Status, &run.TotalGrossCents, &run.TotalNetCents, &run.CreatedAt,
		); err != nil {
			return err
		}

		for _, e := range emps {
			if _, err := tx.Exec(c.Request.Context(), `
				INSERT INTO payslips (tenant_id, payroll_run_id, employee_id, gross_cents, deductions_cents, net_cents)
				VALUES ($1, $2, $3, $4, 0, $4)
			`, tenantID, run.ID, e.id, e.salary); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(c, http.StatusConflict, "duplicate_payroll_period", "payroll run already exists for this period")
			return
		}
		httpx.Error(c, http.StatusInternalServerError, "payroll_failed", "failed to generate payroll run")
		return
	}
	httpx.Created(c, run)
}

