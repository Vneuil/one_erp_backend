package http

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
)

var jobdescGateExemptPrefixes = []string{
	"/api/v1/auth",
	"/api/v1/rbac",
	"/api/v1/platform",
	"/api/v1/tenant",
	"/api/v1/companies",
	"/api/v1/hr-self/onboarding-status",
	"/api/v1/hr-self/jobdesc/acknowledge",
}

// JobdescAckGate enforces the First-Login Jobdesc Audit Gate dynamically:
// users with assigned RBAC roles who have NO business module CanView permission
// (e.g. EMPLOYEE portal-only accounts) must acknowledge their Job Description
// before accessing other routes.
func JobdescAckGate(manager *tenantMgr.Manager) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if manager == nil {
			return c.Next()
		}
		path := c.Path()
		for _, p := range jobdescGateExemptPrefixes {
			if strings.HasPrefix(path, p) {
				return c.Next()
			}
		}
		claims := middleware.CurrentUser(c)
		if claims == nil || claims.IsConsultant() || claims.CompanyID == nil {
			return c.Next()
		}
		if !isSubjectToJobdescGate(c) {
			return c.Next()
		}

		tenantDB, err := manager.GetDB(c.UserContext(), *claims.CompanyID)
		if err != nil || tenantDB == nil {
			return c.Next()
		}

		var emp domain.Employee
		q := tenantDB.WithContext(c.UserContext()).Model(&domain.Employee{})
		if strings.TrimSpace(claims.Email) != "" {
			err = q.Where("user_id = ? OR LOWER(email) = LOWER(?)", claims.UserID, strings.TrimSpace(claims.Email)).First(&emp).Error
		} else {
			err = q.Where("user_id = ?", claims.UserID).First(&emp).Error
		}
		if err != nil {
			// If employee record hasn't been created yet, don't deadlock login.
			return c.Next()
		}

		if !emp.IsJobdescAcknowledged {
			return apperrors.New(
				fiber.StatusForbidden,
				"JOBDESC_ACK_REQUIRED",
				"Anda wajib membaca dan menyetujui Job Description Anda sebelum mengakses menu lain.",
				map[string]any{"employeeId": emp.ID},
				nil,
			)
		}
		return c.Next()
	}
}

func isSubjectToJobdescGate(c *fiber.Ctx) bool {
	ctx := c.UserContext()
	if actor.IsRBACActive(ctx) {
		perms, ok := actor.PermissionsFrom(ctx)
		if !ok {
			return false
		}
		for _, p := range perms {
			if p.CanView || p.CanCreate || p.CanEdit || p.CanManage || p.CanApprove {
				return false
			}
		}
		return true
	}
	// Legacy fallback when RBAC is not active: admin/manager bypass; plain "employee" role gated.
	hasEmployee := false
	for _, r := range actor.RolesFrom(ctx) {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "admin", "superadmin", "super_admin", "owner", "manager":
			return false
		case "employee":
			hasEmployee = true
		}
	}
	return hasEmployee
}
