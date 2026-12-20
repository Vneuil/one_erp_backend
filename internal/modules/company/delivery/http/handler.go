package http

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/company/application"
	"github.com/divinecoid/one-backend/internal/modules/company/domain"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const maxCompanyAssetBytes = 5 << 20 // 5 MB

type Handler struct {
	uc             application.CompanyUseCase
	store          storage.Storage
	canEditCompany func(ctx context.Context, userID uuid.UUID) bool
}

func NewHandler(uc application.CompanyUseCase, store storage.Storage) *Handler {
	return &Handler{uc: uc, store: store}
}

func (h *Handler) SetCompanyPermissionChecker(fn func(ctx context.Context, userID uuid.UUID) bool) {
	h.canEditCompany = fn
}

func resolveTargetCompanyID(c *fiber.Ctx, useCurrent bool) (uuid.UUID, error) {
	claims := middleware.CurrentUser(c)
	if useCurrent {
		if claims == nil || claims.CompanyID == nil {
			return uuid.Nil, apperrors.NewBadRequest("Tidak ada perusahaan aktif pada sesi ini")
		}
		return *claims.CompanyID, nil
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid company ID format")
	}
	if claims != nil && !claims.IsConsultant() {
		if claims.CompanyID == nil || *claims.CompanyID != id {
			return uuid.Nil, apperrors.NewForbidden("Anda tidak memiliki akses ke data perusahaan ini")
		}
	}
	return id, nil
}

func (h *Handler) requireCompanyAdmin(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Sesi login diperlukan. Silakan login terlebih dahulu.")
	}
	if claims.IsConsultant() || strings.EqualFold(claims.Role, "admin") {
		return nil
	}
	if h.canEditCompany != nil && h.canEditCompany(c.UserContext(), claims.UserID) {
		return nil
	}
	return apperrors.NewForbidden("Role Anda tidak memiliki izin pada modul Company untuk mengubah profil perusahaan")
}

func readCompanyImageUpload(fh *multipart.FileHeader) ([]byte, error) {
	if fh.Size > maxCompanyAssetBytes {
		return nil, apperrors.NewBadRequest("Ukuran gambar maksimal 5 MB")
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return nil, apperrors.NewBadRequest("Format gambar harus PNG atau JPG/JPEG")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, apperrors.NewBadRequest("Gagal membaca file yang diunggah")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCompanyAssetBytes+1))
	if err != nil {
		return nil, apperrors.NewBadRequest("Gagal membaca file yang diunggah")
	}
	if len(data) > maxCompanyAssetBytes {
		return nil, apperrors.NewBadRequest("Ukuran gambar maksimal 5 MB")
	}
	return data, nil
}

func (h *Handler) Create(c *fiber.Ctx) error {
	if err := h.requireCompanyAdmin(c); err != nil {
		return err
	}
	var dto application.CreateCompanyDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	company, err := h.uc.Create(c.UserContext(), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Company created successfully", company)
}

func (h *Handler) GetCurrent(c *fiber.Ctx) error {
	return h.getByID(c, true)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	return h.getByID(c, false)
}

func (h *Handler) getByID(c *fiber.Ctx, useCurrent bool) error {
	id, err := resolveTargetCompanyID(c, useCurrent)
	if err != nil {
		return err
	}
	company, err := h.uc.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Company retrieved successfully", company)
}

func (h *Handler) List(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims != nil && !claims.IsConsultant() {
		if claims.CompanyID == nil {
			meta := types.NewPaginationMeta(0, 1, 20)
			return response.SuccessWithMeta(c, fiber.StatusOK, "Companies retrieved successfully", []domain.Company{}, meta)
		}
		company, err := h.uc.GetByID(c.UserContext(), *claims.CompanyID)
		if err != nil {
			return err
		}
		meta := types.NewPaginationMeta(1, 1, 20)
		return response.SuccessWithMeta(c, fiber.StatusOK, "Companies retrieved successfully", []domain.Company{*company}, meta)
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	companies, meta, err := h.uc.List(c.UserContext(), query)
	if err != nil {
		return err
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Companies retrieved successfully", companies, meta)
}

func (h *Handler) UpdateCurrent(c *fiber.Ctx) error {
	return h.update(c, true)
}

func (h *Handler) Update(c *fiber.Ctx) error {
	return h.update(c, false)
}

func (h *Handler) update(c *fiber.Ctx, useCurrent bool) error {
	if err := h.requireCompanyAdmin(c); err != nil {
		return err
	}
	id, err := resolveTargetCompanyID(c, useCurrent)
	if err != nil {
		return err
	}

	var dto application.UpdateCompanyDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	company, err := h.uc.Update(c.UserContext(), id, dto)
	if err != nil {
		return err
	}

	return response.OK(c, "Company updated successfully", company)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	if err := h.requireCompanyAdmin(c); err != nil {
		return err
	}
	id, err := resolveTargetCompanyID(c, false)
	if err != nil {
		return err
	}

	if err := h.uc.Delete(c.UserContext(), id); err != nil {
		return err
	}

	return response.OK(c, "Company deleted successfully", nil)
}

func (h *Handler) UploadCurrentLogo(c *fiber.Ctx) error {
	return h.uploadAsset(c, true, "logo")
}

func (h *Handler) UploadLogo(c *fiber.Ctx) error {
	return h.uploadAsset(c, false, "logo")
}

func (h *Handler) UploadCurrentSignature(c *fiber.Ctx) error {
	return h.uploadAsset(c, true, "signature")
}

func (h *Handler) UploadSignature(c *fiber.Ctx) error {
	return h.uploadAsset(c, false, "signature")
}

func (h *Handler) uploadAsset(c *fiber.Ctx, useCurrent bool, kind string) error {
	if err := h.requireCompanyAdmin(c); err != nil {
		return err
	}
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("Penyimpanan berkas belum dikonfigurasi. Silakan hubungi administrator.")
	}
	id, err := resolveTargetCompanyID(c, useCurrent)
	if err != nil {
		return err
	}
	existing, err := h.uc.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}

	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return apperrors.NewBadRequest("File wajib diunggah pada field 'file'")
	}
	content, err := readCompanyImageUpload(fh)
	if err != nil {
		return err
	}

	prefix := fmt.Sprintf("company-assets/%s/%s", id.String(), kind)
	saved, err := attachment.Save(c.UserContext(), h.store, prefix, fh.Filename, content)
	if err != nil {
		return err
	}

	var updated *domain.Company
	var oldKey string
	if kind == "logo" {
		oldKey = existing.LogoKey
		updated, err = h.uc.SetLogoKey(c.UserContext(), id, saved.Key)
	} else {
		oldKey = existing.SignatureKey
		updated, err = h.uc.SetSignatureKey(c.UserContext(), id, saved.Key)
	}
	if err != nil {
		attachment.Discard(c.UserContext(), h.store, saved.Key)
		return err
	}
	if oldKey != "" && oldKey != saved.Key {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}

	return response.OK(c, "Asset uploaded successfully", updated)
}

func (h *Handler) GetCurrentLogo(c *fiber.Ctx) error {
	return h.streamAsset(c, true, "logo")
}

func (h *Handler) GetLogo(c *fiber.Ctx) error {
	return h.streamAsset(c, false, "logo")
}

func (h *Handler) GetCurrentSignature(c *fiber.Ctx) error {
	return h.streamAsset(c, true, "signature")
}

func (h *Handler) GetSignature(c *fiber.Ctx) error {
	return h.streamAsset(c, false, "signature")
}

func (h *Handler) streamAsset(c *fiber.Ctx, useCurrent bool, kind string) error {
	id, err := resolveTargetCompanyID(c, useCurrent)
	if err != nil {
		return err
	}
	company, err := h.uc.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}

	key := company.LogoKey
	if kind == "signature" {
		key = company.SignatureKey
	}
	if key == "" {
		return apperrors.NewNotFound("Asset not found")
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return c.Redirect(key, fiber.StatusTemporaryRedirect)
	}
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("File storage is not configured.")
	}

	data, err := attachment.Load(c.UserContext(), h.store, key)
	if err != nil {
		return err
	}

	ext := strings.ToLower(filepath.Ext(key))
	contentType := "image/png"
	if ext == ".jpg" || ext == ".jpeg" {
		contentType = "image/jpeg"
	}

	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s%s\"", kind, ext))
	c.Set("Cache-Control", "private, max-age=300")
	return c.Send(data)
}

func (h *Handler) DeleteCurrentLogo(c *fiber.Ctx) error {
	return h.deleteAsset(c, true, "logo")
}

func (h *Handler) DeleteLogo(c *fiber.Ctx) error {
	return h.deleteAsset(c, false, "logo")
}

func (h *Handler) DeleteCurrentSignature(c *fiber.Ctx) error {
	return h.deleteAsset(c, true, "signature")
}

func (h *Handler) DeleteSignature(c *fiber.Ctx) error {
	return h.deleteAsset(c, false, "signature")
}

func (h *Handler) deleteAsset(c *fiber.Ctx, useCurrent bool, kind string) error {
	if err := h.requireCompanyAdmin(c); err != nil {
		return err
	}
	id, err := resolveTargetCompanyID(c, useCurrent)
	if err != nil {
		return err
	}
	existing, err := h.uc.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}

	var oldKey string
	var updated *domain.Company
	if kind == "logo" {
		oldKey = existing.LogoKey
		updated, err = h.uc.SetLogoKey(c.UserContext(), id, "")
	} else {
		oldKey = existing.SignatureKey
		updated, err = h.uc.SetSignatureKey(c.UserContext(), id, "")
	}
	if err != nil {
		return err
	}
	if oldKey != "" {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Asset removed successfully", updated)
}
