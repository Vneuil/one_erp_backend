package application

import (
	"context"
	"strings"

	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// The background photo is private: these only ever act on the caller's own user.

func (uc *authUseCase) GetBackgroundKey(ctx context.Context, userID uuid.UUID) (string, error) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return "", apperrors.NewNotFound("User not found")
	}
	return user.BackgroundKey, nil
}

func (uc *authUseCase) SetBackgroundKey(ctx context.Context, userID uuid.UUID, key string) (*userApp.UserResponseDTO, error) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve user")
	}
	if user == nil {
		return nil, apperrors.NewNotFound("User not found")
	}
	user.BackgroundKey = strings.TrimSpace(key)
	if err := uc.userRepo.Update(ctx, user); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update background")
	}
	dto := uc.enrichUserDTO(ctx, user)
	return &dto, nil
}
