package application

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
)

type UserUseCase interface {
	Create(ctx context.Context, dto CreateUserDTO) (*UserResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	List(ctx context.Context, query types.PaginationQuery, companyID *uuid.UUID) ([]UserResponseDTO, types.PaginationMeta, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateUserDTO) (*UserResponseDTO, error)
	AssignRole(ctx context.Context, id uuid.UUID, dto AssignRoleDTO) (*UserResponseDTO, error)
	SetSignatureKey(ctx context.Context, id uuid.UUID, key string) (*UserResponseDTO, error)
	GetSignatureKey(ctx context.Context, id uuid.UUID) (string, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type userUseCase struct {
	repo domain.UserRepository
}

func NewUserUseCase(repo domain.UserRepository) UserUseCase {
	return &userUseCase{repo: repo}
}

func (uc *userUseCase) Create(ctx context.Context, dto CreateUserDTO) (*UserResponseDTO, error) {
	email := strings.ToLower(strings.TrimSpace(dto.Email))
	name := strings.TrimSpace(dto.Name)

	validationErrors := make(map[string]string)
	if email == "" {
		validationErrors["email"] = "Email is required"
	}
	if name == "" {
		validationErrors["name"] = "Name is required"
	}
	if len(dto.Password) < 6 {
		validationErrors["password"] = "Password must be at least 6 characters"
	}
	if len(validationErrors) > 0 {
		return nil, apperrors.NewValidation(validationErrors)
	}

	existing, err := uc.repo.GetByEmail(ctx, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing email")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("User with this email already exists")
	}

	hash, err := utils.HashPassword(dto.Password)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to hash password")
	}

	role := dto.Role
	if role == "" {
		role = domain.RoleStaff
	}

	var requestedIDs *[]uuid.UUID
	if len(dto.RoleIDs) > 0 {
		requestedIDs = &dto.RoleIDs
	}
	roleIDs := ResolveRequestedRoleIDs(dto.RoleID, requestedIDs)
	var primaryRoleID *uuid.UUID
	if len(roleIDs) > 0 {
		id := roleIDs[0]
		primaryRoleID = &id
	}

	if err := uc.guardCreate(ctx, role, roleIDs); err != nil {
		return nil, err
	}

	user := &domain.User{
		CompanyID:    dto.CompanyID,
		Name:         name,
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		RoleID:       primaryRoleID,
		IsActive:     true,
		HasLoggedIn:  false,
	}

	if err := uc.repo.Create(ctx, user); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create user")
	}

	if len(roleIDs) > 0 {
		if err := uc.repo.ReplaceUserRoles(ctx, user.ID, roleIDs); err != nil {
			return nil, ownerAware(err, "Failed to assign user roles")
		}
	}

	res := ToUserResponse(user)
	res.RoleIDs = roleIDs
	return &res, nil
}

func (uc *userUseCase) GetByID(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error) {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}

	roleIDs, err := uc.repo.GetRoleIDsByUserID(ctx, user.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user roles")
	}

	res := ToUserResponse(user)
	res.RoleIDs = roleIDs
	if len(roleIDs) > 0 {
		primary := roleIDs[0]
		res.RoleID = &primary
	} else {
		res.RoleID = nil
	}
	return &res, nil
}

func (uc *userUseCase) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	user, err := uc.repo.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	return user, nil
}

func (uc *userUseCase) List(ctx context.Context, query types.PaginationQuery, companyID *uuid.UUID) ([]UserResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()

	users, total, err := uc.repo.List(ctx, query, companyID)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list users")
	}

	ids := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	rolesMap, err := uc.repo.GetRoleIDsByUserIDs(ctx, ids)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to load user roles")
	}

	dtos := make([]UserResponseDTO, len(users))
	for i := range users {
		dto := ToUserResponse(&users[i])
		if rids, ok := rolesMap[users[i].ID]; ok && len(rids) > 0 {
			dto.RoleIDs = rids
			primary := rids[0]
			dto.RoleID = &primary
		}
		dtos[i] = dto
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return dtos, meta, nil
}

func (uc *userUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateUserDTO) (*UserResponseDTO, error) {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}

	sensitive := (dto.Role != nil && *dto.Role != user.Role) || (dto.IsActive != nil && *dto.IsActive != user.IsActive)
	if dto.Role != nil && *dto.Role != user.Role && !mayGrantAdmin(ctx) {
		return nil, errAdminOnly()
	}
	if err := uc.guardChange(ctx, user, sensitive); err != nil {
		return nil, err
	}

	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		if name == "" {
			return nil, apperrors.NewBadRequest("Name cannot be empty")
		}
		user.Name = name
	}
	if dto.Role != nil {
		user.Role = *dto.Role
	}
	if dto.IsActive != nil {
		user.IsActive = *dto.IsActive
	}

	if err := uc.repo.Update(ctx, user); err != nil {
		return nil, ownerAware(err, "Failed to update user")
	}

	roleIDs, _ := uc.repo.GetRoleIDsByUserID(ctx, user.ID)
	response := ToUserResponse(user)
	response.RoleIDs = roleIDs
	if len(roleIDs) > 0 {
		primary := roleIDs[0]
		response.RoleID = &primary
	}
	return &response, nil
}

func (uc *userUseCase) AssignRole(ctx context.Context, id uuid.UUID, dto AssignRoleDTO) (*UserResponseDTO, error) {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}

	roleIDs := ResolveRequestedRoleIDs(dto.RoleID, dto.RoleIDs)
	if err := uc.guardAssign(ctx, user, roleIDs); err != nil {
		return nil, err
	}
	if err := uc.repo.ReplaceUserRoles(ctx, user.ID, roleIDs); err != nil {
		return nil, ownerAware(err, "Failed to assign roles")
	}

	if len(roleIDs) > 0 {
		primary := roleIDs[0]
		user.RoleID = &primary
	} else {
		user.RoleID = nil
	}

	res := ToUserResponse(user)
	res.RoleIDs = roleIDs
	return &res, nil
}

func (uc *userUseCase) SetSignatureKey(ctx context.Context, id uuid.UUID, key string) (*UserResponseDTO, error) {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}
	user.SignatureKey = strings.TrimSpace(key)
	if err := uc.repo.Update(ctx, user); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update user signature")
	}
	roleIDs, _ := uc.repo.GetRoleIDsByUserID(ctx, user.ID)
	res := ToUserResponse(user)
	res.RoleIDs = roleIDs
	if len(roleIDs) > 0 {
		primary := roleIDs[0]
		res.RoleID = &primary
	}
	return &res, nil
}

func (uc *userUseCase) GetSignatureKey(ctx context.Context, id uuid.UUID) (string, error) {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return "", apperrors.NewNotFound("User not found")
	}
	return user.SignatureKey, nil
}

func (uc *userUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	user, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return apperrors.NewNotFound("User not found")
	}

	if err := uc.guardChange(ctx, user, true); err != nil {
		return err
	}

	if err := uc.repo.Delete(ctx, id); err != nil {
		return ownerAware(err, "Failed to delete user")
	}

	return nil
}

// ownerAware passes a permission refusal from the repository through unchanged.
func ownerAware(err error, message string) error {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return apperrors.NewInternal(err, message)
}
