package http

import (
	"fmt"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/user/application"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const maxUserSignatureBytes = 5 << 20 // 5 MB

type Handler struct {
	uc     application.UserUseCase
	syncer application.EmployeeSyncer
	store  storage.Storage
}

func NewHandler(uc application.UserUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) SetEmployeeSyncer(s application.EmployeeSyncer) {
	h.syncer = s
}

func (h *Handler) SetStorage(store storage.Storage) {
	h.store = store
}

func resolveCompanyID(c *fiber.Ctx, userCompanyID *uuid.UUID) *uuid.UUID {
	if userCompanyID != nil && *userCompanyID != uuid.Nil {
		return userCompanyID
	}
	if claims := middleware.CurrentUser(c); claims != nil && claims.CompanyID != nil && *claims.CompanyID != uuid.Nil {
		return claims.CompanyID
	}
	return nil
}

func (h *Handler) Create(c *fiber.Ctx) error {
	var dto application.CreateUserDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	// If caller is authenticated, default companyId to caller's companyId if not set
	claims := middleware.CurrentUser(c)
	if claims != nil && dto.CompanyID == nil {
		dto.CompanyID = claims.CompanyID
	}

	user, err := h.uc.Create(c.UserContext(), dto)
	if err != nil {
		return err
	}

	if h.syncer != nil {
		if cid := resolveCompanyID(c, user.CompanyID); cid != nil {
			if info, err := h.syncer.SyncUserToEmployee(c.UserContext(), *cid, user, true); err == nil && info != nil {
				application.ApplyLinkedEmployee(user, info)
			}
		}
	}

	return response.Created(c, "User created successfully", user)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}

	user, err := h.uc.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}

	if h.syncer != nil {
		if cid := resolveCompanyID(c, user.CompanyID); cid != nil {
			enriched := h.syncer.EnrichUsers(c.UserContext(), *cid, []application.UserResponseDTO{*user})
			if len(enriched) == 1 {
				user = &enriched[0]
			}
		}
	}

	return response.OK(c, "User retrieved successfully", user)
}

func (h *Handler) List(c *fiber.Ctx) error {
	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	var companyID *uuid.UUID
	claims := middleware.CurrentUser(c)
	if claims != nil {
		companyID = claims.CompanyID
	}

	users, meta, err := h.uc.List(c.UserContext(), query, companyID)
	if err != nil {
		return err
	}

	if h.syncer != nil && companyID != nil && *companyID != uuid.Nil {
		users = h.syncer.EnrichUsers(c.UserContext(), *companyID, users)
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Users retrieved successfully", users, meta)
}

func (h *Handler) Update(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}

	var dto application.UpdateUserDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	user, err := h.uc.Update(c.UserContext(), id, dto)
	if err != nil {
		return err
	}

	if h.syncer != nil {
		if cid := resolveCompanyID(c, user.CompanyID); cid != nil {
			if info, err := h.syncer.SyncUserToEmployee(c.UserContext(), *cid, user, false); err == nil && info != nil {
				application.ApplyLinkedEmployee(user, info)
			}
		}
	}

	return response.OK(c, "User updated successfully", user)
}

func (h *Handler) AssignRole(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}

	var dto application.AssignRoleDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	user, err := h.uc.AssignRole(c.UserContext(), id, dto)
	if err != nil {
		return err
	}

	if h.syncer != nil {
		if cid := resolveCompanyID(c, user.CompanyID); cid != nil {
			if info, err := h.syncer.SyncUserToEmployee(c.UserContext(), *cid, user, true); err == nil && info != nil {
				application.ApplyLinkedEmployee(user, info)
			}
		}
	}

	return response.OK(c, "Role assigned successfully", user)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}

	if err := h.uc.Delete(c.UserContext(), id); err != nil {
		return err
	}

	return response.OK(c, "User deleted successfully", nil)
}

func (h *Handler) UploadSignature(c *fiber.Ctx) error {
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("Penyimpanan berkas belum dikonfigurasi. Silakan hubungi administrator.")
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}
	oldKey, err := h.uc.GetSignatureKey(c.UserContext(), id)
	if err != nil {
		return err
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return apperrors.NewBadRequest("File wajib diunggah pada field 'file'")
	}
	content, err := attachment.ReadImageUpload(fh, maxUserSignatureBytes)
	if err != nil {
		return err
	}
	prefix := fmt.Sprintf("user-assets/%s/signature", id.String())
	saved, err := attachment.Save(c.UserContext(), h.store, prefix, fh.Filename, content)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetSignatureKey(c.UserContext(), id, saved.Key)
	if err != nil {
		attachment.Discard(c.UserContext(), h.store, saved.Key)
		return err
	}
	if oldKey != "" && oldKey != saved.Key {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Signature uploaded successfully", updated)
}

func (h *Handler) DeleteSignature(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}
	oldKey, err := h.uc.GetSignatureKey(c.UserContext(), id)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetSignatureKey(c.UserContext(), id, "")
	if err != nil {
		return err
	}
	if oldKey != "" {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Signature removed successfully", updated)
}
