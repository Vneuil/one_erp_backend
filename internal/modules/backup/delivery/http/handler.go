package http

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/backup/application"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
	"github.com/divinecoid/one-backend/internal/modules/backup/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct {
	uc           application.BackupUseCase
	maxRestoreMB int64
}

func NewHandler(uc application.BackupUseCase, maxRestoreMB int64) *Handler {
	if maxRestoreMB <= 0 {
		maxRestoreMB = 256
	}
	return &Handler{uc: uc, maxRestoreMB: maxRestoreMB}
}

func requireCompanyContext(c *fiber.Ctx) (*utils.JWTClaims, uuid.UUID, error) {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return nil, uuid.Nil, apperrors.NewUnauthorized("Authentication required")
	}
	if claims.CompanyID == nil {
		return nil, uuid.Nil, apperrors.NewBadRequest("No active company")
	}
	return claims, *claims.CompanyID, nil
}

func (h *Handler) Status(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	res, err := h.uc.GetStatus(c.UserContext(), companyID)
	if err != nil {
		return err
	}
	return response.OK(c, "Status backup berhasil dimuat", res)
}

func (h *Handler) List(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage, _ := strconv.Atoi(c.Query("perPage", "20"))
	includeCP := c.Query("includeControlPlane", "true") != "false"

	res, err := h.uc.ListJobs(c.UserContext(), domain.JobListFilter{
		CompanyID:           companyID,
		IncludeControlPlane: includeCP,
		Status:              c.Query("status"),
		Scope:               c.Query("scope"),
		TriggerType:         c.Query("triggerType"),
		Page:                page,
		PerPage:             perPage,
	})
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat backup berhasil dimuat", res)
}

func (h *Handler) RunNow(c *fiber.Ctx) error {
	claims, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}

	var dto application.RunBackupDTO
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&dto); err != nil {
			return apperrors.NewBadRequest("Payload request tidak valid")
		}
	}

	actorName := actor.NameFrom(c.UserContext())
	if actorName == "" {
		actorName = claims.Email
	}

	jobs, err := h.uc.TriggerManualBackup(c.UserContext(), companyID, dto, claims.UserID, actorName)
	if err != nil {
		return err
	}
	return response.Created(c, "Proses backup ke R2 dimulai", jobs)
}

func (h *Handler) Download(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	jobID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID arsip backup tidak valid")
	}

	rc, size, fileName, err := h.uc.DownloadBackup(c.UserContext(), companyID, jobID)
	if err != nil {
		return err
	}
	if fileName == "" {
		fileName = "backup.sql.gz"
	}

	c.Set("Content-Type", "application/gzip")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName))
	if size > 0 {
		return c.SendStream(rc, int(size))
	}
	return c.SendStream(rc)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	jobID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID arsip backup tidak valid")
	}
	if err := h.uc.DeleteBackup(c.UserContext(), companyID, jobID); err != nil {
		return err
	}
	return response.OK(c, "Arsip backup berhasil dihapus", nil)
}

func (h *Handler) GetSettings(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	res, err := h.uc.GetSetting(c.UserContext(), companyID)
	if err != nil {
		return err
	}
	return response.OK(c, "Pengaturan backup berhasil dimuat", res)
}

func (h *Handler) UpdateSettings(c *fiber.Ctx) error {
	claims, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}

	var dto application.UpdateSettingDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload pengaturan backup tidak valid")
	}

	actorName := actor.NameFrom(c.UserContext())
	if actorName == "" {
		actorName = claims.Email
	}

	res, err := h.uc.UpdateSetting(c.UserContext(), companyID, dto, actorName)
	if err != nil {
		return err
	}
	return response.OK(c, "Pengaturan backup berhasil disimpan", res)
}

func (h *Handler) Prune(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	res, err := h.uc.PruneAllScopes(c.UserContext(), companyID)
	if err != nil {
		return err
	}
	return response.OK(c, "Pembersihan arsip backup selesai", res)
}

func (h *Handler) ListRestores(c *fiber.Ctx) error {
	_, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage, _ := strconv.Atoi(c.Query("perPage", "20"))
	res, err := h.uc.ListRestoreJobs(c.UserContext(), companyID, page, perPage)
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat restore berhasil dimuat", res)
}

func (h *Handler) RestoreFromR2(c *fiber.Ctx) error {
	claims, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}
	var dto application.RestoreFromR2DTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload restore tidak valid")
	}
	actorName := actor.NameFrom(c.UserContext())
	if actorName == "" {
		actorName = claims.Email
	}
	job, err := h.uc.TriggerRestoreFromR2(c.UserContext(), companyID, dto, claims.UserID, actorName)
	if err != nil {
		return err
	}
	return response.Created(c, "Proses restore database dari R2 dimulai", job)
}

func (h *Handler) RestoreFromUpload(c *fiber.Ctx) error {
	claims, companyID, err := requireCompanyContext(c)
	if err != nil {
		return err
	}

	mediaType, params, err := mime.ParseMediaType(c.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") || params["boundary"] == "" {
		return apperrors.NewBadRequest("Request harus berupa multipart/form-data dengan file .sql.gz atau .sql")
	}

	var bodyStream io.Reader = c.Request().BodyStream()
	if bodyStream == nil {
		bodyStream = bytes.NewReader(c.Body())
	}

	mr := multipart.NewReader(bodyStream, params["boundary"])
	maxBytes := h.maxRestoreMB * 1024 * 1024

	var (
		confirmText string
		tmpPath     string
		fileName    string
		sizeBytes   int64
		sha256Hex   string
	)
	cleanupTmp := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
			tmpPath = ""
		}
	}

	for {
		part, partErr := mr.NextPart()
		if partErr == io.EOF {
			break
		}
		if partErr != nil {
			cleanupTmp()
			return apperrors.NewBadRequest("Gagal membaca stream upload file backup")
		}

		formName := part.FormName()
		if formName == "confirmText" {
			buf := make([]byte, 64)
			n, _ := io.ReadFull(part, buf)
			confirmText = strings.TrimSpace(string(buf[:n]))
			_ = part.Close()
			continue
		}

		if formName == "file" {
			if tmpPath != "" {
				_ = part.Close()
				cleanupTmp()
				return apperrors.NewBadRequest("Hanya satu file yang dapat diunggah per proses restore")
			}

			fileName = filepath.Base(part.FileName())
			lower := strings.ToLower(fileName)
			if !strings.HasSuffix(lower, ".sql.gz") && !strings.HasSuffix(lower, ".gz") && !strings.HasSuffix(lower, ".sql") {
				_ = part.Close()
				cleanupTmp()
				return apperrors.NewBadRequest("Format file harus .sql.gz atau .sql")
			}

			tmpFile, createErr := os.CreateTemp("", "one-erp-restore-upload-*")
			if createErr != nil {
				_ = part.Close()
				cleanupTmp()
				return apperrors.NewInternal(createErr, "Gagal menyiapkan penyimpanan sementara")
			}
			tmpPath = tmpFile.Name()

			hasher := sha256.New()
			limited := io.LimitReader(part, maxBytes+1)
			mw := io.MultiWriter(tmpFile, hasher)
			written, copyErr := io.CopyBuffer(mw, limited, make([]byte, 32*1024))
			closeFileErr := tmpFile.Close()
			_ = part.Close()

			if copyErr != nil || closeFileErr != nil {
				cleanupTmp()
				return apperrors.NewBadRequest("Gagal menyimpan stream file backup")
			}
			if written == 0 {
				cleanupTmp()
				return apperrors.NewBadRequest("File backup kosong")
			}
			if written > maxBytes {
				cleanupTmp()
				return apperrors.NewBadRequest(fmt.Sprintf("Ukuran file melebihi batas maksimum %d MB", h.maxRestoreMB))
			}

			sizeBytes = written
			sha256Hex = hex.EncodeToString(hasher.Sum(nil))
			continue
		}

		_ = part.Close()
	}

	if tmpPath == "" {
		return apperrors.NewBadRequest("Pilih file backup (.sql.gz atau .sql) terlebih dahulu")
	}

	isGz, err := infrastructure.IsGzipFile(tmpPath)
	if err != nil {
		cleanupTmp()
		return apperrors.NewBadRequest("Gagal memeriksa format file upload")
	}
	lowerName := strings.ToLower(fileName)
	if (strings.HasSuffix(lowerName, ".sql.gz") || strings.HasSuffix(lowerName, ".gz")) && !isGz {
		cleanupTmp()
		return apperrors.NewBadRequest("Ekstensi file adalah .gz/.sql.gz tetapi isi file bukan format gzip yang valid")
	}

	actorName := actor.NameFrom(c.UserContext())
	if actorName == "" {
		actorName = claims.Email
	}

	job, err := h.uc.TriggerRestoreFromFile(
		c.UserContext(),
		companyID,
		tmpPath,
		fileName,
		sizeBytes,
		sha256Hex,
		isGz,
		confirmText,
		claims.UserID,
		actorName,
	)
	if err != nil {
		return err
	}
	return response.Created(c, "File diterima, proses restore database dimulai", job)
}
