package application

import (
	"context"
	"log/slog"
	"strings"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/modules/hrm/infrastructure"
	rbacInfra "github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	tenantInfra "github.com/divinecoid/one-backend/internal/modules/tenant/infrastructure"
	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type userEmployeeSyncer struct {
	cpDB      *gorm.DB
	tenantMgr *tenantMgr.Manager
}

// NewUserEmployeeSyncer builds an adapter implementing user/application.EmployeeSyncer
// so control-plane user changes synchronize 1:1 with tenant HR employee records.
func NewUserEmployeeSyncer(cpDB *gorm.DB, mgr *tenantMgr.Manager) userApp.EmployeeSyncer {
	return &userEmployeeSyncer{cpDB: cpDB, tenantMgr: mgr}
}

func (s *userEmployeeSyncer) lookupRolesDetails(ctx context.Context, roleIDs []uuid.UUID) (names []string, jobDesc string) {
	if s.cpDB == nil || len(roleIDs) == 0 {
		return nil, ""
	}
	rbacRepo := rbacInfra.NewRBACRepository(s.cpDB)
	roles, err := rbacRepo.ListRolesByIDs(ctx, roleIDs)
	if err != nil || len(roles) == 0 {
		return nil, ""
	}
	byID := make(map[uuid.UUID]struct{ name, jd string }, len(roles))
	for _, r := range roles {
		byID[r.ID] = struct{ name, jd string }{r.Name, r.JobDescription}
	}
	var jds []string
	for _, id := range roleIDs {
		if info, ok := byID[id]; ok {
			if info.name != "" {
				names = append(names, info.name)
			}
			if jd := strings.TrimSpace(info.jd); jd != "" {
				jds = append(jds, jd)
			}
		}
	}
	return names, strings.Join(jds, "\n\n")
}

func (s *userEmployeeSyncer) SyncUserToEmployee(
	ctx context.Context,
	companyID uuid.UUID,
	u *userApp.UserResponseDTO,
	ensureMembership bool,
) (*userApp.LinkedEmployeeInfo, error) {
	if u == nil || companyID == uuid.Nil {
		return nil, nil
	}

	if ensureMembership && s.cpDB != nil {
		memberRepo := tenantInfra.NewCompanyMembershipRepository(s.cpDB)
		if existing, err := memberRepo.GetByUserAndCompany(ctx, u.ID, companyID); err == nil && existing == nil {
			_ = memberRepo.Create(ctx, &tenantDomain.CompanyMembership{
				UserID:    u.ID,
				CompanyID: companyID,
				Role:      string(u.Role),
				Status:    tenantDomain.MembershipStatusActive,
			})
		}
	}

	roleIDs := u.RoleIDs
	if len(roleIDs) == 0 && u.RoleID != nil && *u.RoleID != uuid.Nil {
		roleIDs = []uuid.UUID{*u.RoleID}
	}
	roleNames, roleJobDesc := s.lookupRolesDetails(ctx, roleIDs)
	primaryRoleName := ""
	if len(roleNames) > 0 {
		primaryRoleName = roleNames[0]
	}
	info := &userApp.LinkedEmployeeInfo{
		RoleName:  primaryRoleName,
		RoleNames: roleNames,
	}

	if s.tenantMgr == nil {
		return info, nil
	}
	tenantDB, err := s.tenantMgr.GetDB(ctx, companyID)
	if err != nil {
		slog.Warn("user->employee sync skipped: tenant DB unavailable", "company_id", companyID, "error", err)
		return info, nil
	}

	hrmRepo := infrastructure.NewHRMRepository(tenantDB)
	hrisRepo := infrastructure.NewHRISRepository(tenantDB)

	emp, err := hrisRepo.FindEmployeeByEmailOrUser(ctx, u.ID, u.Email)
	if err != nil {
		slog.Warn("user->employee lookup failed", "user_id", u.ID, "error", err)
		return info, nil
	}

	if emp == nil {
		created, err := EnsureEmployeeForMember(ctx, hrmRepo, MemberIdentity{
			Name:  u.Name,
			Email: u.Email,
			Role:  string(u.Role),
		})
		if err != nil {
			slog.Warn("user->employee auto-create failed", "user_id", u.ID, "error", err)
			return info, nil
		}
		if created {
			emp, _ = hrmRepo.FindEmployeeByEmail(ctx, u.Email)
		}
	}

	if emp == nil {
		return info, nil
	}

	changed := false
	if emp.UserID == nil || *emp.UserID != u.ID {
		uid := u.ID
		emp.UserID = &uid
		changed = true
	}
	if emp.CompanyID == nil {
		cid := companyID
		emp.CompanyID = &cid
		changed = true
	}
	if n := strings.TrimSpace(u.Name); n != "" && emp.Name != n {
		emp.Name = n
		changed = true
	}
	if !u.IsActive && !isInactiveEmployeeStatus(emp.Status) {
		emp.Status = "Inactive"
		changed = true
	} else if u.IsActive && strings.EqualFold(emp.Status, "Inactive") {
		emp.Status = "Active"
		changed = true
	}
	if emp.ContractStatus == "" {
		emp.ContractStatus = domain.ContractPermanent
		changed = true
	}
	if emp.PayCycle == "" {
		emp.PayCycle = domain.PayCycleMonthly
		changed = true
	}
	if strings.TrimSpace(emp.JobDescription) == "" && strings.TrimSpace(roleJobDesc) != "" {
		emp.JobDescription = strings.TrimSpace(roleJobDesc)
		if emp.JobdescVersion <= 0 {
			emp.JobdescVersion = 1
		}
		changed = true
	}

	if changed {
		if err := hrmRepo.UpdateEmployee(ctx, emp); err != nil {
			slog.Warn("user->employee update failed", "employee_id", emp.ID, "error", err)
		}
	}

	empID := emp.ID
	info.EmployeeID = &empID
	info.EmployeeNIP = emp.NIP
	info.Department = emp.Department
	info.Position = emp.Role
	info.EmployeeStatus = emp.Status
	return info, nil
}

func (s *userEmployeeSyncer) EnrichUsers(
	ctx context.Context,
	companyID uuid.UUID,
	users []userApp.UserResponseDTO,
) []userApp.UserResponseDTO {
	if len(users) == 0 {
		return users
	}

	roleNames := make(map[uuid.UUID]string)
	if s.cpDB != nil && companyID != uuid.Nil {
		rbacRepo := rbacInfra.NewRBACRepository(s.cpDB)
		if roles, err := rbacRepo.ListRolesByCompany(ctx, companyID); err == nil {
			for _, r := range roles {
				roleNames[r.ID] = r.Name
			}
		}
	}

	byUserID := make(map[uuid.UUID]domain.Employee)
	byEmail := make(map[string]domain.Employee)
	if s.tenantMgr != nil && companyID != uuid.Nil {
		if tenantDB, err := s.tenantMgr.GetDB(ctx, companyID); err == nil && tenantDB != nil {
			var emps []domain.Employee
			if err := tenantDB.WithContext(ctx).Model(&domain.Employee{}).Find(&emps).Error; err == nil {
				for _, e := range emps {
					if e.UserID != nil && *e.UserID != uuid.Nil {
						byUserID[*e.UserID] = e
					}
					if em := strings.ToLower(strings.TrimSpace(e.Email)); em != "" {
						if _, exists := byEmail[em]; !exists {
							byEmail[em] = e
						}
					}
				}
			}
		}
	}

	for i := range users {
		rids := users[i].RoleIDs
		if len(rids) == 0 && users[i].RoleID != nil && *users[i].RoleID != uuid.Nil {
			rids = []uuid.UUID{*users[i].RoleID}
			users[i].RoleIDs = rids
		}
		if len(rids) > 0 {
			var names []string
			for _, rid := range rids {
				if name, ok := roleNames[rid]; ok && name != "" {
					names = append(names, name)
				}
			}
			if len(names) > 0 {
				users[i].RoleNames = names
				users[i].RoleName = names[0]
			}
		}
		var matched *domain.Employee
		if e, ok := byUserID[users[i].ID]; ok {
			matched = &e
		} else if e, ok := byEmail[strings.ToLower(strings.TrimSpace(users[i].Email))]; ok {
			matched = &e
		}
		if matched != nil {
			id := matched.ID
			users[i].EmployeeID = &id
			users[i].EmployeeNIP = matched.NIP
			users[i].Department = matched.Department
			users[i].Position = matched.Role
			users[i].EmployeeStatus = matched.Status
		}
	}
	return users
}
