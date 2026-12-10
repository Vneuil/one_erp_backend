package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	rbacApp "github.com/divinecoid/one-backend/internal/modules/rbac/application"
	rbacInfra "github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	tenantInfra "github.com/divinecoid/one-backend/internal/modules/tenant/infrastructure"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	userInfra "github.com/divinecoid/one-backend/internal/modules/user/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AccountProvisioner auto-provisions a login account in the control-plane DB
// when HR registers a new employee.
type AccountProvisioner interface {
	ProvisionEmployeeAccount(ctx context.Context, companyID uuid.UUID, name, email string) (*ProvisionedAccountDTO, error)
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

func (p *controlPlaneAccountProvisioner) ProvisionEmployeeAccount(ctx context.Context, companyID uuid.UUID, name, email string) (*ProvisionedAccountDTO, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || companyID == uuid.Nil {
		return nil, nil
	}

	userRepo := userInfra.NewUserRepository(p.cpDB)
	rbacRepo := rbacInfra.NewRBACRepository(p.cpDB)
	rbacUC := rbacApp.NewRBACUseCase(rbacRepo)
	memberRepo := tenantInfra.NewCompanyMembershipRepository(p.cpDB)

	// Ensure EMPLOYEE system role exists for this company.
	roles, err := rbacUC.ListRoles(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("ensure roles: %w", err)
	}
	var employeeRoleID *uuid.UUID
	for _, r := range roles {
		if strings.EqualFold(r.Name, "EMPLOYEE") {
			id := r.ID
			employeeRoleID = &id
			break
		}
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
				Role:      string(userDomain.RoleStaff),
				Status:    tenantDomain.MembershipStatusActive,
			})
		}
		return &ProvisionedAccountDTO{
			UserID:       existing.ID,
			Email:        existing.Email,
			IsNewAccount: false,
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
		Role:         userDomain.RoleStaff,
		RoleID:       employeeRoleID,
		IsActive:     true,
		HasLoggedIn:  false,
	}
	if err := userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	_ = memberRepo.Create(ctx, &tenantDomain.CompanyMembership{
		UserID:    user.ID,
		CompanyID: companyID,
		Role:      string(userDomain.RoleStaff),
		Status:    tenantDomain.MembershipStatusActive,
	})

	return &ProvisionedAccountDTO{
		UserID:            user.ID,
		Email:             user.Email,
		TemporaryPassword: tempPass,
		IsNewAccount:      true,
	}, nil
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
