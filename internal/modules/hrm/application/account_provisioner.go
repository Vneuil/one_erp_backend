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
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LinkedAccountInfo represents the control-plane login account metadata
// synchronized 1:1 with a tenant employee record.
type LinkedAccountInfo struct {
	UserID             uuid.UUID   `json:"userId"`
	Email              string      `json:"email"`
	LegacyRole         string      `json:"legacyRole"`
	RbacRoleID         *uuid.UUID  `json:"rbacRoleId,omitempty"`
	RbacRoleIDs        []uuid.UUID `json:"rbacRoleIds,omitempty"`
	RbacRoleName       string      `json:"rbacRoleName,omitempty"`
	RbacRoleNames      []string    `json:"rbacRoleNames,omitempty"`
	RoleJobDescription string      `json:"-"`
	IsActive           bool        `json:"isActive"`
	HasLoggedIn        bool        `json:"hasLoggedIn"`
}

// SyncUserAccountPatch carries employee field mutations that synchronize back
// to the control-plane User record.
type SyncUserAccountPatch struct {
	Name        *string
	Email       *string
	RbacRoleID  *uuid.UUID
	RbacRoleIDs []uuid.UUID
	HasRoleID   bool
	IsActive    *bool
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

// MultiRoleAccountProvisioner is optionally implemented by provisioners that
// support assigning multiple RBAC roles during employee creation/update.
type MultiRoleAccountProvisioner interface {
	ProvisionEmployeeAccountMulti(ctx context.Context, companyID uuid.UUID, name, email string, roleIDs []uuid.UUID) (*ProvisionedAccountDTO, error)
}

// AccountEmailLookup is optionally implemented by provisioners that can tell
// which login account, if any, already uses an email.
type AccountEmailLookup interface {
	FindUserIDByEmail(ctx context.Context, email string) (*uuid.UUID, error)
}

// ensureAccountUnclaimed refuses an email whose login account already belongs to
// another employee: provisioning would link both records to the same login.
func ensureAccountUnclaimed(ctx context.Context, p AccountProvisioner, repo domain.HRMRepository, email string) error {
	lookup, ok := p.(AccountEmailLookup)
	if !ok {
		return nil
	}
	userID, err := lookup.FindUserIDByEmail(ctx, email)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa akun login")
	}
	if userID == nil {
		return nil
	}
	owner, err := repo.EmployeeNameByUserID(ctx, *userID)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa akun login")
	}
	if owner != "" {
		return apperrors.NewBadRequest(fmt.Sprintf("Email %s sudah dipakai akun login karyawan %s. Gunakan email lain.", email, owner))
	}
	return nil
}

func (p *controlPlaneAccountProvisioner) FindUserIDByEmail(ctx context.Context, email string) (*uuid.UUID, error) {
	user, err := userInfra.NewUserRepository(p.cpDB).GetByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || user == nil {
		return nil, err
	}
	return &user.ID, nil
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

func legacyRoleForRBACNames(roleNames []string) userDomain.UserRole {
	best := userDomain.RoleStaff
	for _, name := range roleNames {
		r := legacyRoleForRBACName(name)
		if r == userDomain.RoleAdmin {
			return userDomain.RoleAdmin
		}
		if r == userDomain.RoleManager {
			best = userDomain.RoleManager
		}
	}
	return best
}

// checkRoleAssignmentPrivilege prevents privilege escalation when non-admin
// callers assign or change an employee's RBAC roles. Checks module permissions
// dynamically instead of hardcoded role names (while also guarding legacy
// admin/owner names when perms is empty).
func checkRoleAssignmentPrivilege(ctx context.Context, targetRoleName string, perms []rbacDomain.Permission) error {
	if actor.IsAdminOrOwner(ctx) || actor.CanEditModule(ctx, "rbac") {
		return nil
	}
	lowerName := strings.ToLower(strings.TrimSpace(targetRoleName))
	switch lowerName {
	case "admin", "superadmin", "super_admin", "owner":
		return apperrors.NewForbidden("Hanya akun dengan izin modul RBAC atau Owner/Admin yang diizinkan menetapkan role Administrator atau Owner.")
	}
	sensitiveModules := map[string]bool{
		"payroll":            true,
		"rbac":               true,
		"users":              true,
		"backup":             true,
		"final-doc-override": true,
		"finance":            true,
		"banking":            true,
		"tax":                true,
		"accounting":         true,
	}
	callerCanEditPayroll := actor.CanEditPayroll(ctx)
	for _, p := range perms {
		mod := strings.ToLower(strings.TrimSpace(p.Module))
		hasAccess := p.CanView || p.CanCreate || p.CanEdit || p.CanManage || p.CanApprove
		if !hasAccess || !sensitiveModules[mod] {
			continue
		}
		if mod == "payroll" && callerCanEditPayroll {
			continue
		}
		if actor.IsRBACActive(ctx) && actor.CanViewModule(ctx, mod) {
			continue
		}
		return apperrors.NewForbidden(fmt.Sprintf("Role Anda tidak diizinkan menetapkan role dengan akses modul sensitif (%s).", mod))
	}
	return nil
}

func (p *controlPlaneAccountProvisioner) resolveAndValidateRoles(
	ctx context.Context,
	companyID uuid.UUID,
	requestedRoleIDs []uuid.UUID,
) ([]rbacApp.RoleResponseDTO, error) {
	rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)
	rbacUC := rbacApp.NewRBACUseCase(rbacRepo)

	roles, err := rbacUC.ListRoles(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("ensure roles: %w", err)
	}

	byID := make(map[uuid.UUID]rbacApp.RoleResponseDTO, len(roles))
	for _, r := range roles {
		byID[r.ID] = r
	}

	seen := make(map[uuid.UUID]bool)
	selected := make([]rbacApp.RoleResponseDTO, 0, len(requestedRoleIDs))
	for _, id := range requestedRoleIDs {
		if id == uuid.Nil || seen[id] {
			continue
		}
		r, ok := byID[id]
		if !ok {
			return nil, apperrors.NewBadRequest("Role RBAC tidak ditemukan untuk perusahaan ini")
		}
		seen[id] = true
		selected = append(selected, r)
	}

	if len(selected) == 0 && len(requestedRoleIDs) == 0 {
		for i := range roles {
			if strings.EqualFold(roles[i].Name, "EMPLOYEE") {
				selected = append(selected, roles[i])
				break
			}
		}
	}

	for _, sel := range selected {
		perms, err := rbacRepo.ListPermissionsByRole(ctx, sel.ID)
		if err != nil {
			return nil, fmt.Errorf("load role permissions: %w", err)
		}
		if err := checkRoleAssignmentPrivilege(ctx, sel.Name, perms); err != nil {
			return nil, err
		}
	}

	return selected, nil
}

func summarizeSelectedRoles(selected []rbacApp.RoleResponseDTO) (ids []uuid.UUID, names []string, primaryID *uuid.UUID, primaryName, combinedJD string) {
	if len(selected) == 0 {
		return []uuid.UUID{}, []string{}, nil, "", ""
	}
	ids = make([]uuid.UUID, 0, len(selected))
	names = make([]string, 0, len(selected))
	var jds []string
	for _, r := range selected {
		ids = append(ids, r.ID)
		names = append(names, r.Name)
		if jd := strings.TrimSpace(r.JobDescription); jd != "" {
			jds = append(jds, jd)
		}
	}
	first := ids[0]
	primaryID = &first
	primaryName = names[0]
	if len(jds) == 1 {
		combinedJD = jds[0]
	} else if len(jds) > 1 {
		combinedJD = strings.Join(jds, "\n\n")
	}
	return
}

func (p *controlPlaneAccountProvisioner) ProvisionEmployeeAccount(
	ctx context.Context,
	companyID uuid.UUID,
	name, email string,
	roleID *uuid.UUID,
) (*ProvisionedAccountDTO, error) {
	var ids []uuid.UUID
	if roleID != nil && *roleID != uuid.Nil {
		ids = []uuid.UUID{*roleID}
	}
	return p.ProvisionEmployeeAccountMulti(ctx, companyID, name, email, ids)
}

func (p *controlPlaneAccountProvisioner) ProvisionEmployeeAccountMulti(
	ctx context.Context,
	companyID uuid.UUID,
	name, email string,
	roleIDs []uuid.UUID,
) (*ProvisionedAccountDTO, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || companyID == uuid.Nil {
		return nil, nil
	}

	userRepo := userInfra.NewUserRepository(p.cpDB)
	memberRepo := tenantInfra.NewCompanyMembershipRepository(p.cpDB)
	rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)

	selected, err := p.resolveAndValidateRoles(ctx, companyID, roleIDs)
	if err != nil {
		return nil, err
	}
	targetIDs, targetNames, targetPrimaryID, targetPrimaryName, targetJobdesc := summarizeSelectedRoles(selected)
	legacyRole := legacyRoleForRBACNames(targetNames)

	existing, err := userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("lookup user: %w", err)
	}
	if existing != nil {
		if m, err := memberRepo.GetByUserAndCompany(ctx, existing.ID, companyID); err == nil && m == nil {
			_ = memberRepo.Create(ctx, &tenantDomain.CompanyMembership{
				UserID:    existing.ID,
				CompanyID: companyID,
				Role:      string(legacyRole),
				Status:    tenantDomain.MembershipStatusActive,
			})
		}
		if len(roleIDs) > 0 && len(targetIDs) > 0 {
			if existing.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) && !actor.CanEditModule(ctx, "rbac") {
				return nil, apperrors.NewForbidden("Hanya Owner/Admin yang dapat mengubah role akun Administrator.")
			}
			// Roles first: a refused Owner grant must not leave the account role changed.
			if err := userRepo.ReplaceUserRoles(ctx, existing.ID, targetIDs); err != nil {
				return nil, err
			}
			existing.RoleID = targetPrimaryID
			existing.Role = legacyRole
			if err := userRepo.Update(ctx, existing); err != nil {
				return nil, fmt.Errorf("update existing user role: %w", err)
			}
		} else {
			curIDs, _ := userRepo.GetRoleIDsByUserID(ctx, existing.ID)
			if len(curIDs) > 0 {
				if roles, err := rbacRepo.ListRolesByIDs(ctx, curIDs); err == nil && len(roles) > 0 {
					byID := make(map[uuid.UUID]rbacDomain.Role, len(roles))
					for _, r := range roles {
						byID[r.ID] = r
					}
					targetIDs = make([]uuid.UUID, 0, len(curIDs))
					targetNames = make([]string, 0, len(curIDs))
					var jds []string
					for _, id := range curIDs {
						if r, ok := byID[id]; ok {
							targetIDs = append(targetIDs, r.ID)
							targetNames = append(targetNames, r.Name)
							if jd := strings.TrimSpace(r.JobDescription); jd != "" {
								jds = append(jds, jd)
							}
						}
					}
					if len(targetIDs) > 0 {
						first := targetIDs[0]
						targetPrimaryID = &first
						targetPrimaryName = targetNames[0]
						targetJobdesc = strings.Join(jds, "\n\n")
					}
				}
			}
		}
		return &ProvisionedAccountDTO{
			UserID:             existing.ID,
			Email:              existing.Email,
			IsNewAccount:       false,
			RbacRoleID:         targetPrimaryID,
			RbacRoleIDs:        targetIDs,
			RbacRoleName:       targetPrimaryName,
			RbacRoleNames:      targetNames,
			RoleJobDescription: targetJobdesc,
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
		RoleID:       targetPrimaryID,
		IsActive:     true,
		HasLoggedIn:  false,
	}
	if err := userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	if len(targetIDs) > 0 {
		_ = userRepo.ReplaceUserRoles(ctx, user.ID, targetIDs)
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
		RbacRoleID:         targetPrimaryID,
		RbacRoleIDs:        targetIDs,
		RbacRoleName:       targetPrimaryName,
		RbacRoleNames:      targetNames,
		RoleJobDescription: targetJobdesc,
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

	if user.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) && !actor.CanEditModule(ctx, "rbac") {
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

	var roleIDs []uuid.UUID
	var roleNames []string
	var roleName, roleJobDesc string
	if patch.HasRoleID {
		requested := patch.RbacRoleIDs
		if len(requested) == 0 && patch.RbacRoleID != nil && *patch.RbacRoleID != uuid.Nil {
			requested = []uuid.UUID{*patch.RbacRoleID}
		}
		if len(requested) > 0 {
			selected, err := p.resolveAndValidateRoles(ctx, companyID, requested)
			if err != nil {
				return nil, err
			}
			var primaryID *uuid.UUID
			roleIDs, roleNames, primaryID, roleName, roleJobDesc = summarizeSelectedRoles(selected)
			user.RoleID = primaryID
			user.Role = legacyRoleForRBACNames(roleNames)
		} else {
			user.RoleID = nil
			user.Role = userDomain.RoleStaff
			roleIDs = []uuid.UUID{}
			roleNames = []string{}
		}
		if err := userRepo.ReplaceUserRoles(ctx, user.ID, roleIDs); err != nil {
			return nil, fmt.Errorf("sync user_roles: %w", err)
		}
	} else {
		curIDs, _ := userRepo.GetRoleIDsByUserID(ctx, user.ID)
		if len(curIDs) > 0 {
			if roles, err := rbacRepo.ListRolesByIDs(ctx, curIDs); err == nil {
				byID := make(map[uuid.UUID]rbacDomain.Role, len(roles))
				for _, r := range roles {
					byID[r.ID] = r
				}
				var jds []string
				for _, id := range curIDs {
					if r, ok := byID[id]; ok {
						roleIDs = append(roleIDs, r.ID)
						roleNames = append(roleNames, r.Name)
						if jd := strings.TrimSpace(r.JobDescription); jd != "" {
							jds = append(jds, jd)
						}
					}
				}
				if len(roleNames) > 0 {
					roleName = roleNames[0]
					roleJobDesc = strings.Join(jds, "\n\n")
				}
			}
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
		RbacRoleIDs:        roleIDs,
		RbacRoleName:       roleName,
		RbacRoleNames:      roleNames,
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
	if user.Role == userDomain.RoleAdmin && !actor.IsAdminOrOwner(ctx) && !actor.CanEditModule(ctx, "rbac") {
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

	type userRow struct {
		ID          uuid.UUID
		Email       string
		Role        string
		RoleID      *uuid.UUID
		IsActive    bool
		HasLoggedIn bool
	}
	var rows []userRow
	err := p.cpDB.WithContext(ctx).
		Table("users").
		Select("id, email, role, role_id, is_active, has_logged_in").
		Where("id IN ? AND deleted_at IS NULL", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	userRepo := userInfra.NewUserRepository(p.cpDB)
	roleIDsByUser, _ := userRepo.GetRoleIDsByUserIDs(ctx, ids)

	allRoleIDsSet := make(map[uuid.UUID]bool)
	for _, r := range rows {
		rids := roleIDsByUser[r.ID]
		if len(rids) == 0 && r.RoleID != nil && *r.RoleID != uuid.Nil {
			rids = []uuid.UUID{*r.RoleID}
			roleIDsByUser[r.ID] = rids
		}
		for _, rid := range rids {
			allRoleIDsSet[rid] = true
		}
	}
	allRoleIDs := make([]uuid.UUID, 0, len(allRoleIDsSet))
	for rid := range allRoleIDsSet {
		allRoleIDs = append(allRoleIDs, rid)
	}
	roleNameMap := make(map[uuid.UUID]string, len(allRoleIDs))
	if len(allRoleIDs) > 0 {
		rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)
		if roles, err := rbacRepo.ListRolesByIDs(ctx, allRoleIDs); err == nil {
			for _, role := range roles {
				roleNameMap[role.ID] = role.Name
			}
		}
	}

	for _, r := range rows {
		rids := roleIDsByUser[r.ID]
		rnames := make([]string, 0, len(rids))
		for _, rid := range rids {
			if n, ok := roleNameMap[rid]; ok && n != "" {
				rnames = append(rnames, n)
			}
		}
		var primaryID *uuid.UUID
		var primaryName string
		if len(rids) > 0 {
			tmp := rids[0]
			primaryID = &tmp
		}
		if len(rnames) > 0 {
			primaryName = rnames[0]
		}
		out[r.ID] = LinkedAccountInfo{
			UserID:        r.ID,
			Email:         r.Email,
			LegacyRole:    r.Role,
			RbacRoleID:    primaryID,
			RbacRoleIDs:   rids,
			RbacRoleName:  primaryName,
			RbacRoleNames: rnames,
			IsActive:      r.IsActive,
			HasLoggedIn:   r.HasLoggedIn,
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
