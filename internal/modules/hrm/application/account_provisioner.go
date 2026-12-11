package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	rbacApp "github.com/divinecoid/one-backend/internal/modules/rbac/application"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	rbacInfra "github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	tenantInfra "github.com/divinecoid/one-backend/internal/modules/tenant/infrastructure"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	userInfra "github.com/divinecoid/one-backend/internal/modules/user/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LinkedAccountInfo represents the control-plane login account metadata
// synchronized 1:1 with a tenant employee record.
type LinkedAccountInfo struct {
	UserID             uuid.UUID  `json:"userId"`
	Email              string     `json:"email"`
	LegacyRole         string     `json:"legacyRole"`
	RbacRoleID         *uuid.UUID `json:"rbacRoleId,omitempty"`
	RbacRoleName       string     `json:"rbacRoleName,omitempty"`
	RoleJobDescription string     `json:"-"`
	IsActive           bool       `json:"isActive"`
	HasLoggedIn        bool       `json:"hasLoggedIn"`
}

// SyncUserAccountPatch carries employee field mutations that synchronize back
// to the control-plane User record.
type SyncUserAccountPatch struct {
	Name       *string
	Email      *string
	RbacRoleID *uuid.UUID
	HasRoleID  bool
	IsActive   *bool
}

// AccountProvisioner synchronizes login accounts and RBAC roles in the
// control-plane DB when HR manages employees in a tenant DB.
type AccountProvisioner interface {
	ProvisionEmployeeAccount(ctx context.Context, companyID uuid.UUID, name, email string, roleID *uuid.UUID) (*ProvisionedAccountDTO, error)
	SyncEmployeeAccount(ctx context.Context, companyID uuid.UUID, userID uuid.UUID, patch SyncUserAccountPatch) (*LinkedAccountInfo, error)
	DeactivateEmployeeAccount(ctx context.Context, userID uuid.UUID) error
	LookupAccountsByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]LinkedAccountInfo, error)
	ResetEmployeePassword(ctx context.Context, userID uuid.UUID) (string, error)
}

type controlPlaneAccountProvisioner struct {
	cpDB *gorm.DB
}

func NewControlPlaneAccountProvisioner(cpDB *gorm.DB) AccountProvisioner {
	if cpDB == nil {
		return nil
	}
	return &controlPlaneAccountProvisioner{cpDB: cpDB}
}

func generateTemporaryPassword() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "OneErp!" + strings.ToUpper(hex.EncodeToString(buf)), nil
}

func legacyRoleForRBACName(roleName string) userDomain.UserRole {
	switch strings.ToLower(strings.TrimSpace(roleName)) {
	case "admin", "superadmin", "super_admin", "owner":
		return userDomain.RoleAdmin
	case "manager":
		return userDomain.RoleManager
	default:
		return userDomain.RoleStaff
	}
}

// checkRoleAssignmentPrivilege prevents privilege escalation when non-admin
// callers (e.g. HRIS_GENERAL) assign or change an employee's RBAC role.
func checkRoleAssignmentPrivilege(ctx context.Context, targetRoleName string, perms []rbacDomain.Permission) error {
	if actor.IsAdminOrOwner(ctx) {
		return nil
	}
	lowerName := strings.ToLower(strings.TrimSpace(targetRoleName))
	switch lowerName {
	case "admin", "superadmin", "super_admin", "owner":
		return apperrors.NewForbidden("Hanya Owner/Admin yang diizinkan menetapkan role Administrator atau Owner.")
	}
	if !actor.CanEditPayroll(ctx) {
		if lowerName == "hris_payroll" {
			return apperrors.NewForbidden("Role Anda (HRIS_GENERAL) tidak diizinkan menetapkan role HRIS_PAYROLL.")
		}
		for _, p := range perms {
			mod := strings.ToLower(strings.TrimSpace(p.Module))
			hasAccess := p.CanView || p.CanCreate || p.CanEdit || p.CanManage || p.CanApprove
			if !hasAccess {
				continue
			}
			switch mod {
			case "payroll", "rbac", "users", "finance", "banking", "tax", "accounting":
				return apperrors.NewForbidden(fmt.Sprintf("Role Anda tidak diizinkan menetapkan role dengan akses modul sensitif (%s).", mod))
			}
		}
	}
	return nil
}

func (p *controlPlaneAccountProvisioner) resolveAndValidateRole(
	ctx context.Context,
	companyID uuid.UUID,
	requestedRoleID *uuid.UUID,
) (*rbacApp.RoleResponseDTO, error) {
	rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)
	rbacUC := rbacApp.NewRBACUseCase(rbacRepo)

	roles, err := rbacUC.ListRoles(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("ensure roles: %w", err)
	}

	var selected *rbacApp.RoleResponseDTO
	if requestedRoleID != nil && *requestedRoleID != uuid.Nil {
		for i := range roles {
			if roles[i].ID == *requestedRoleID {
				selected = &roles[i]
				break
			}
		}
		if selected == nil {
			return nil, apperrors.NewBadRequest("Role RBAC tidak ditemukan untuk perusahaan ini")
		}
	} else {
		for i := range roles {
			if strings.EqualFold(roles[i].Name, "EMPLOYEE") {
				selected = &roles[i]
				break
			}
		}
	}

	if selected == nil {
		return nil, nil
	}

	perms, err := rbacRepo.ListPermissionsByRole(ctx, selected.ID)
	if err != nil {
		return nil, fmt.Errorf("load role permissions: %w", err)
	}
	if err := checkRoleAssignmentPrivilege(ctx, selected.Name, perms); err != nil {
		return nil, err
	}
	return selected, nil
}

func (p *controlPlaneAccountProvisioner) ProvisionEmployeeAccount(
	ctx context.Context,
	companyID uuid.UUID,
	name, email string,
	roleID *uuid.UUID,
) (*ProvisionedAccountDTO, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || companyID == uuid.Nil {
		return nil, nil
	}

	userRepo := userInfra.NewUserRepository(p.cpDB)
	memberRepo := tenantInfra.NewCompanyMembershipRepository(p.cpDB)

	targetRole, err := p.resolveAndValidateRole(ctx, companyID, roleID)
	if err != nil {
		return nil, err
	}
	var targetRoleID *uuid.UUID
	var targetRoleName, targetRoleJobdesc string
	legacyRole := userDomain.RoleStaff
	if targetRole != nil {
		id := targetRole.ID
		targetRoleID = &id
		targetRoleName = targetRole.Name
		targetRoleJobdesc = targetRole.JobDescription
		legacyRole = legacyRoleForRBACName(targetRole.Name)
	}

	existing, err := userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("lookup user: %w", err)
	}
	if existing != nil {
		// Ensure membership exists for this company.
		if m, err := memberRepo.GetByUserAndCompany(ctx, existing.ID, companyID); err == nil && m == nil {
			_ = memberRepo.Create(ctx, &tenantDomain.CompanyMembership{
				UserID:    existing.ID,
				CompanyID: companyID,
				Role:      string(legacyRole),
				Status:    tenantDomain.MembershipStatusActive,
			})
		}
		// If a specific role was requested on link, update role (while guarding Admin accounts).
		if roleID != nil && *roleID != uuid.Nil && targetRoleID != nil {
			if existing.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) {
				return nil, apperrors.NewForbidden("Hanya Owner/Admin yang dapat mengubah role akun Administrator.")
			}
			existing.RoleID = targetRoleID
			existing.Role = legacyRole
			if err := userRepo.Update(ctx, existing); err != nil {
				return nil, fmt.Errorf("update existing user role: %w", err)
			}
		} else if existing.RoleID != nil {
			rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)
			if r, err := rbacRepo.GetRoleByID(ctx, *existing.RoleID); err == nil && r != nil {
				targetRoleID = &r.ID
				targetRoleName = r.Name
				targetRoleJobdesc = r.JobDescription
			}
		}
		return &ProvisionedAccountDTO{
			UserID:             existing.ID,
			Email:              existing.Email,
			IsNewAccount:       false,
			RbacRoleID:         targetRoleID,
			RbacRoleName:       targetRoleName,
			RoleJobDescription: targetRoleJobdesc,
		}, nil
	}

	tempPass, err := generateTemporaryPassword()
	if err != nil {
		return nil, fmt.Errorf("generate temp password: %w", err)
	}
	hash, err := utils.HashPassword(tempPass)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &userDomain.User{
		CompanyID:    &companyID,
		Name:         strings.TrimSpace(name),
		Email:        email,
		PasswordHash: hash,
		Role:         legacyRole,
		RoleID:       targetRoleID,
		IsActive:     true,
		HasLoggedIn:  false,
	}
	if err := userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	_ = memberRepo.Create(ctx, &tenantDomain.CompanyMembership{
		UserID:    user.ID,
		CompanyID: companyID,
		Role:      string(legacyRole),
		Status:    tenantDomain.MembershipStatusActive,
	})

	return &ProvisionedAccountDTO{
		UserID:             user.ID,
		Email:              user.Email,
		TemporaryPassword:  tempPass,
		IsNewAccount:       true,
		RbacRoleID:         targetRoleID,
		RbacRoleName:       targetRoleName,
		RoleJobDescription: targetRoleJobdesc,
	}, nil
}

func (p *controlPlaneAccountProvisioner) SyncEmployeeAccount(
	ctx context.Context,
	companyID uuid.UUID,
	userID uuid.UUID,
	patch SyncUserAccountPatch,
) (*LinkedAccountInfo, error) {
	if userID == uuid.Nil || companyID == uuid.Nil {
		return nil, nil
	}
	userRepo := userInfra.NewUserRepository(p.cpDB)
	rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)

	user, err := userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("lookup user: %w", err)
	}
	if user == nil {
		return nil, nil
	}

	if user.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) {
		if patch.HasRoleID || (patch.IsActive != nil && !*patch.IsActive) {
			return nil, apperrors.NewForbidden("Hanya Owner/Admin yang dapat mengubah role atau menonaktifkan akun Administrator.")
		}
	}

	if patch.Name != nil {
		if n := strings.TrimSpace(*patch.Name); n != "" {
			user.Name = n
		}
	}
	if patch.Email != nil {
		newEmail := strings.ToLower(strings.TrimSpace(*patch.Email))
		if newEmail != "" && newEmail != strings.ToLower(strings.TrimSpace(user.Email)) {
			other, err := userRepo.GetByEmail(ctx, newEmail)
			if err != nil {
				return nil, fmt.Errorf("check email conflict: %w", err)
			}
			if other != nil && other.ID != user.ID {
				return nil, apperrors.NewConflict("Email sudah digunakan oleh akun pengguna lain")
			}
			user.Email = newEmail
		}
	}

	var roleName, roleJobDesc string
	if patch.HasRoleID {
		targetRole, err := p.resolveAndValidateRole(ctx, companyID, patch.RbacRoleID)
		if err != nil {
			return nil, err
		}
		if targetRole != nil {
			id := targetRole.ID
			user.RoleID = &id
			user.Role = legacyRoleForRBACName(targetRole.Name)
			roleName = targetRole.Name
			roleJobDesc = targetRole.JobDescription
		} else {
			user.RoleID = nil
			user.Role = userDomain.RoleStaff
		}
	} else if user.RoleID != nil {
		if r, err := rbacRepo.GetRoleByID(ctx, *user.RoleID); err == nil && r != nil {
			roleName = r.Name
			roleJobDesc = r.JobDescription
		}
	}

	if patch.IsActive != nil {
		user.IsActive = *patch.IsActive
	}

	if err := userRepo.Update(ctx, user); err != nil {
		return nil, fmt.Errorf("sync user account: %w", err)
	}

	return &LinkedAccountInfo{
		UserID:             user.ID,
		Email:              user.Email,
		LegacyRole:         string(user.Role),
		RbacRoleID:         user.RoleID,
		RbacRoleName:       roleName,
		RoleJobDescription: roleJobDesc,
		IsActive:           user.IsActive,
		HasLoggedIn:        user.HasLoggedIn,
	}, nil
}

func (p *controlPlaneAccountProvisioner) DeactivateEmployeeAccount(ctx context.Context, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return nil
	}
	userRepo := userInfra.NewUserRepository(p.cpDB)
	user, err := userRepo.GetByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("lookup user: %w", err)
	}
	if user == nil {
		return nil
	}
	if user.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) {
		return apperrors.NewForbidden("Tidak dapat menonaktifkan akun Administrator.")
	}
	user.IsActive = false
	return userRepo.Update(ctx, user)
}

func (p *controlPlaneAccountProvisioner) LookupAccountsByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]LinkedAccountInfo, error) {
	out := make(map[uuid.UUID]LinkedAccountInfo)
	seen := make(map[uuid.UUID]bool, len(userIDs))
	ids := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id != uuid.Nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}

	type row struct {
		ID           uuid.UUID
		Email        string
		Role         string
		RoleID       *uuid.UUID
		RbacRoleName string
		IsActive     bool
		HasLoggedIn  bool
	}
	var rows []row
	err := p.cpDB.WithContext(ctx).
		Table("users").
		Select("users.id, users.email, users.role, users.role_id, COALESCE(roles.name, '') AS rbac_role_name, users.is_active, users.has_logged_in").
		Joins("LEFT JOIN roles ON roles.id = users.role_id AND roles.deleted_at IS NULL").
		Where("users.id IN ? AND users.deleted_at IS NULL", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = LinkedAccountInfo{
			UserID:       r.ID,
			Email:        r.Email,
			LegacyRole:   r.Role,
			RbacRoleID:   r.RoleID,
			RbacRoleName: r.RbacRoleName,
			IsActive:     r.IsActive,
			HasLoggedIn:  r.HasLoggedIn,
		}
	}
	return out, nil
}

func (p *controlPlaneAccountProvisioner) ResetEmployeePassword(ctx context.Context, userID uuid.UUID) (string, error) {
	userRepo := userInfra.NewUserRepository(p.cpDB)
	user, err := userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", fmt.Errorf("user not found")
	}
	tempPass, err := generateTemporaryPassword()
	if err != nil {
		return "", err
	}
	hash, err := utils.HashPassword(tempPass)
	if err != nil {
		return "", err
	}
	user.PasswordHash = hash
	if err := userRepo.Update(ctx, user); err != nil {
		return "", err
	}
	return tempPass, nil
}
