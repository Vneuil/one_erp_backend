package http

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/auth/application"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const maxAuthSignatureBytes = 5 << 20 // 5 MB

type Handler struct {
	uc    application.AuthUseCase
	store storage.Storage
}

func NewHandler(uc application.AuthUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) SetStorage(store storage.Storage) {
	h.store = store
}

func (h *Handler) Register(c *fiber.Ctx) error {
	var dto application.RegisterDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	result, err := h.uc.Register(c.UserContext(), dto)
	if err != nil {
		return err
	}
	if result != nil {
		audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
			CompanyID: result.User.CompanyID,
			UserID:    result.User.ID,
			UserEmail: result.User.Email,
			UserName:  result.User.Name,
			ActorType: "user",
			SubAction: "REGISTER",
			Summary:   "Registrasi akun baru: " + result.User.Email,
		})
	}

	return response.Created(c, "Registration successful", result)
}

func (h *Handler) Login(c *fiber.Ctx) error {
	var dto application.LoginDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	result, err := h.uc.Login(c.UserContext(), dto)
	if err != nil {
		audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
			UserEmail: strings.ToLower(strings.TrimSpace(dto.Email)),
			ActorType: "user",
			SubAction: "LOGIN_FAILED",
			Summary:   "Percobaan login gagal untuk " + strings.ToLower(strings.TrimSpace(dto.Email)),
		})
		return err
	}
	if result != nil {
		audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
			CompanyID: result.User.CompanyID,
			UserID:    result.User.ID,
			UserEmail: result.User.Email,
			UserName:  result.User.Name,
			ActorType: "user",
			SubAction: "LOGIN",
			Summary:   "Login berhasil: " + result.User.Email,
		})
	}

	return response.OK(c, "Login successful", result)
}

func (h *Handler) GetMe(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}

	result, err := h.uc.GetMe(c.UserContext(), claims.UserID)
	if err != nil {
		return err
	}

	return response.OK(c, "User profile retrieved successfully", result)
}

func (h *Handler) ListCompanies(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}

	result, err := h.uc.ListCompanies(c.UserContext(), claims.UserID)
	if err != nil {
		return err
	}

	return response.OK(c, "Company memberships retrieved successfully", result)
}

func (h *Handler) ForgotPassword(c *fiber.Ctx) error {
	var dto application.ForgotPasswordDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	// Intentionally ignore the error: ForgotPassword never returns one for
	// enumeration-relevant cases, and the response is generic regardless of
	// whether the email exists.
	_ = h.uc.ForgotPassword(c.UserContext(), dto)
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		UserEmail: strings.ToLower(strings.TrimSpace(dto.Email)),
		ActorType: "user",
		SubAction: "PASSWORD_RESET",
		Summary:   "Permintaan reset kata sandi untuk " + strings.ToLower(strings.TrimSpace(dto.Email)),
	})

	return response.OK(c, "If an account with that email exists, a password reset link has been sent", nil)
}

func (h *Handler) ResetPassword(c *fiber.Ctx) error {
	var dto application.ResetPasswordDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	if err := h.uc.ResetPassword(c.UserContext(), dto); err != nil {
		return err
	}
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		ActorType: "user",
		SubAction: "PASSWORD_RESET",
		Summary:   "Kata sandi berhasil direset",
	})

	return response.OK(c, "Password has been reset successfully", nil)
}

func (h *Handler) ChangePassword(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}

	var dto application.ChangePasswordDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	if err := h.uc.ChangePassword(c.UserContext(), claims.UserID, dto); err != nil {
		return err
	}
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		CompanyID: claims.CompanyID,
		UserID:    claims.UserID,
		UserEmail: claims.Email,
		ActorType: "user",
		SubAction: "PASSWORD_CHANGE",
		Summary:   "Kata sandi diubah oleh " + claims.Email,
	})

	return response.OK(c, "Password berhasil diubah", nil)
}

func (h *Handler) SwitchCompany(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}

	var dto application.SwitchCompanyDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	result, err := h.uc.SwitchCompany(c.UserContext(), claims.UserID, dto.CompanyID)
	if err != nil {
		return err
	}
	targetCompID := dto.CompanyID
	audit.SetTarget(c.UserContext(), audit.ResolvedAuditTarget{
		CompanyID: &targetCompID,
		UserID:    claims.UserID,
		UserEmail: claims.Email,
		ActorType: "user",
		SubAction: "SWITCH_COMPANY",
		Summary:   "Berpindah ke perusahaan " + targetCompID.String(),
	})

	return response.OK(c, "Company switched successfully", result)
}

func (h *Handler) UpdatePreferences(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}

	var dto application.UpdateThemePreferencesDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	result, err := h.uc.UpdateThemePreferences(c.UserContext(), claims.UserID, dto)
	if err != nil {
		return err
	}

	return response.OK(c, "Theme preferences updated successfully", result)
}

func (h *Handler) UploadMySignature(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("Penyimpanan berkas belum dikonfigurasi. Silakan hubungi administrator.")
	}
	oldKey, err := h.uc.GetSignatureKeyForViewer(c.UserContext(), claims.UserID, claims.CompanyID, claims.IsConsultant(), claims.UserID)
	if err != nil {
		return err
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return apperrors.NewBadRequest("File wajib diunggah pada field 'file'")
	}
	content, err := attachment.ReadImageUpload(fh, maxAuthSignatureBytes)
	if err != nil {
		return err
	}
	prefix := fmt.Sprintf("user-assets/%s/signature", claims.UserID.String())
	saved, err := attachment.Save(c.UserContext(), h.store, prefix, fh.Filename, content)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetSignatureKey(c.UserContext(), claims.UserID, saved.Key)
	if err != nil {
		attachment.Discard(c.UserContext(), h.store, saved.Key)
		return err
	}
	if oldKey != "" && oldKey != saved.Key {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Signature uploaded successfully", updated)
}

func (h *Handler) DeleteMySignature(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	oldKey, err := h.uc.GetSignatureKeyForViewer(c.UserContext(), claims.UserID, claims.CompanyID, claims.IsConsultant(), claims.UserID)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetSignatureKey(c.UserContext(), claims.UserID, "")
	if err != nil {
		return err
	}
	if oldKey != "" {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Signature removed successfully", updated)
}

func (h *Handler) GetMySignature(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	return h.streamSignature(c, claims.UserID)
}

func (h *Handler) GetUserSignature(c *fiber.Ctx) error {
	targetID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid user ID format")
	}
	return h.streamSignature(c, targetID)
}

func (h *Handler) ListCompanySigners(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	if claims.CompanyID == nil || *claims.CompanyID == uuid.Nil {
		return apperrors.NewBadRequest("Tidak ada perusahaan aktif pada sesi ini")
	}
	signers, err := h.uc.ListCompanySigners(c.UserContext(), *claims.CompanyID)
	if err != nil {
		return err
	}
	return response.OK(c, "Company signers retrieved successfully", signers)
}

func (h *Handler) streamSignature(c *fiber.Ctx, targetUserID uuid.UUID) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	key, err := h.uc.GetSignatureKeyForViewer(c.UserContext(), claims.UserID, claims.CompanyID, claims.IsConsultant(), targetUserID)
	if err != nil {
		return err
	}
	if key == "" {
		return apperrors.NewNotFound("Signature not found")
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
	c.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"signature%s\"", ext))
	c.Set("Cache-Control", "private, max-age=300")
	return c.Send(data)
}
