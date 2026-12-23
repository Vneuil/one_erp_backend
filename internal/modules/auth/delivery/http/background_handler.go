package http

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
)

const maxAuthBackgroundBytes = 5 << 20 // 5 MB

func (h *Handler) UploadMyBackground(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("Penyimpanan berkas belum dikonfigurasi. Silakan hubungi administrator.")
	}
	oldKey, err := h.uc.GetBackgroundKey(c.UserContext(), claims.UserID)
	if err != nil {
		return err
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return apperrors.NewBadRequest("File wajib diunggah pada field 'file'")
	}
	content, err := attachment.ReadImageUpload(fh, maxAuthBackgroundBytes)
	if err != nil {
		return err
	}
	prefix := fmt.Sprintf("user-assets/%s/background", claims.UserID.String())
	saved, err := attachment.Save(c.UserContext(), h.store, prefix, fh.Filename, content)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetBackgroundKey(c.UserContext(), claims.UserID, saved.Key)
	if err != nil {
		attachment.Discard(c.UserContext(), h.store, saved.Key)
		return err
	}
	if oldKey != "" && oldKey != saved.Key {
		attachment.Discard(c.UserContext(), h.store, oldKey)
	}
	return response.OK(c, "Background uploaded successfully", updated)
}

func (h *Handler) DeleteMyBackground(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	oldKey, err := h.uc.GetBackgroundKey(c.UserContext(), claims.UserID)
	if err != nil {
		return err
	}
	updated, err := h.uc.SetBackgroundKey(c.UserContext(), claims.UserID, "")
	if err != nil {
		return err
	}
	attachment.Discard(c.UserContext(), h.store, oldKey)
	return response.OK(c, "Background removed successfully", updated)
}

func (h *Handler) GetMyBackground(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	key, err := h.uc.GetBackgroundKey(c.UserContext(), claims.UserID)
	if err != nil {
		return err
	}
	if key == "" {
		return apperrors.NewNotFound("Background not found")
	}
	data, err := attachment.Load(c.UserContext(), h.store, key)
	if err != nil {
		return err
	}
	contentType := "image/png"
	if ext := strings.ToLower(filepath.Ext(key)); ext == ".jpg" || ext == ".jpeg" {
		contentType = "image/jpeg"
	}
	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "private, no-store")
	return c.Send(data)
}
