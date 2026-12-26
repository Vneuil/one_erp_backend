package http

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const procurementRetentionYears = 5

var validDocEntityTypes = map[string]bool{
	"purchase_order":   true,
	"purchase_invoice": true,
	"goods_receipt":    true,
}

var validDocTypes = map[string]bool{
	"invoice":      true,
	"surat_jalan":  true,
	"faktur_pajak": true,
	"other":        true,
}

func normalizeDocType(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	if validDocTypes[t] {
		return t
	}
	return "other"
}

// UploadDocuments accepts multi-file scans (invoice, surat jalan, faktur pajak, etc.),
// compresses scanned images automatically, stores them in object storage, and
// records a 5-year archival retention lock (S3-05).
func (h *Handler) UploadDocuments(c *fiber.Ctx) error {
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("Penyimpanan berkas belum dikonfigurasi. Silakan hubungi administrator.")
	}
	entityType := strings.ToLower(strings.TrimSpace(c.Params("entityType")))
	if !validDocEntityTypes[entityType] {
		return apperrors.NewBadRequest("entityType harus purchase_order, purchase_invoice, atau goods_receipt")
	}
	entityID, err := uuid.Parse(c.Params("entityId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid entityId format")
	}

	form, err := c.MultipartForm()
	if err != nil || form == nil {
		return apperrors.NewBadRequest("Harap unggah file menggunakan multipart/form-data")
	}
	files := form.File["files"]
	if len(files) == 0 {
		files = form.File["file"]
	}
	if len(files) == 0 {
		return apperrors.NewBadRequest("Minimal 1 file harus diunggah pada field 'files'")
	}

	docTypes := form.Value["docTypes"]
	defaultDocType := "other"
	if vals := form.Value["docType"]; len(vals) > 0 && vals[0] != "" {
		defaultDocType = normalizeDocType(vals[0])
	}
	notes := ""
	if vals := form.Value["notes"]; len(vals) > 0 {
		notes = strings.TrimSpace(vals[0])
	}

	db := middleware.TenantDB(c)
	if db == nil {
		return apperrors.NewServiceUnavailable("Database tenant tidak tersedia")
	}

	ctx := h.ctx(c)
	tenantID := middleware.CurrentTenantID(c)
	prefix := fmt.Sprintf("procurement/%s/%s", entityType, entityID.String())
	if tenantID != nil {
		prefix = fmt.Sprintf("tenants/%s/%s", tenantID.String(), prefix)
	}

	uploaderName := actor.NameFrom(ctx)
	if uploaderName == "" {
		uploaderName = actor.EmailFrom(ctx)
	}
	var uploaderID *uuid.UUID
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		idCopy := uid
		uploaderID = &idCopy
	}

	now := time.Now()
	retainUntil := now.AddDate(procurementRetentionYears, 0, 0)
	savedDocs := make([]domain.ProcurementDocument, 0, len(files))

	for i, fh := range files {
		if fh.Size > attachment.MaxBytes {
			return apperrors.NewBadRequest(fmt.Sprintf("File %s melebihi batas 10 MB", fh.Filename))
		}
		f, err := fh.Open()
		if err != nil {
			return apperrors.NewBadRequest("Gagal membaca file " + fh.Filename)
		}
		raw, err := io.ReadAll(io.LimitReader(f, attachment.MaxBytes+1))
		_ = f.Close()
		if err != nil {
			return apperrors.NewBadRequest("Gagal membaca isi file " + fh.Filename)
		}
		if _, err := attachment.Check(fh.Filename, raw); err != nil {
			return err
		}

		origSize := int64(len(raw))
		processed, procName, _, compressed := attachment.CompressIfPossible(fh.Filename, raw)
		stored, err := attachment.Save(ctx, h.store, prefix, procName, processed)
		if err != nil {
			return err
		}

		dt := defaultDocType
		if i < len(docTypes) && strings.TrimSpace(docTypes[i]) != "" {
			dt = normalizeDocType(docTypes[i])
		}

		doc := domain.ProcurementDocument{
			EntityType:     entityType,
			EntityID:       entityID,
			DocType:        dt,
			FileName:       stored.Name,
			ContentType:    stored.ContentType,
			OriginalSize:   origSize,
			StoredSize:     stored.Size,
			Compressed:     compressed,
			StorageKey:     stored.Key,
			UploadedByID:   uploaderID,
			UploadedByName: uploaderName,
			RetentionYears: procurementRetentionYears,
			RetainUntil:    retainUntil,
			Notes:          notes,
		}
		tenantctx.SetTenantID(ctx, &doc.TenantID)
		if err := db.WithContext(ctx).Create(&doc).Error; err != nil {
			attachment.Discard(ctx, h.store, stored.Key)
			return apperrors.NewInternal(err, "Gagal menyimpan metadata dokumen")
		}
		savedDocs = append(savedDocs, doc)
	}

	return response.Created(c, "Dokumen berhasil diunggah", savedDocs)
}

func (h *Handler) ListDocuments(c *fiber.Ctx) error {
	entityType := strings.ToLower(strings.TrimSpace(c.Params("entityType")))
	if !validDocEntityTypes[entityType] {
		return apperrors.NewBadRequest("entityType tidak valid")
	}
	entityID, err := uuid.Parse(c.Params("entityId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid entityId format")
	}
	db := middleware.TenantDB(c)
	if db == nil {
		return apperrors.NewServiceUnavailable("Database tenant tidak tersedia")
	}
	var docs []domain.ProcurementDocument
	ctx := h.ctx(c)
	if err := tenantctx.Scope(ctx, db.WithContext(ctx)).
		Where("entity_type = ? AND entity_id = ?", entityType, entityID).
		Order("created_at desc").
		Find(&docs).Error; err != nil {
		return apperrors.NewInternal(err, "Gagal memuat daftar dokumen")
	}
	return response.OK(c, "Daftar dokumen berhasil dimuat", docs)
}

func (h *Handler) DownloadDocument(c *fiber.Ctx) error {
	docID, err := uuid.Parse(c.Params("docId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid docId format")
	}
	db := middleware.TenantDB(c)
	if db == nil {
		return apperrors.NewServiceUnavailable("Database tenant tidak tersedia")
	}
	ctx := h.ctx(c)
	var doc domain.ProcurementDocument
	if err := tenantctx.Scope(ctx, db.WithContext(ctx)).Where("id = ?", docID).First(&doc).Error; err != nil {
		return apperrors.NewNotFound("Dokumen tidak ditemukan")
	}
	data, err := attachment.Load(ctx, h.store, doc.StorageKey)
	if err != nil {
		return err
	}
	ct := doc.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Set("Content-Type", ct)
	c.Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, doc.FileName))
	return c.Send(data)
}

func (h *Handler) DeleteDocument(c *fiber.Ctx) error {
	docID, err := uuid.Parse(c.Params("docId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid docId format")
	}
	db := middleware.TenantDB(c)
	if db == nil {
		return apperrors.NewServiceUnavailable("Database tenant tidak tersedia")
	}
	ctx := h.ctx(c)
	var doc domain.ProcurementDocument
	if err := tenantctx.Scope(ctx, db.WithContext(ctx)).Where("id = ?", docID).First(&doc).Error; err != nil {
		return apperrors.NewNotFound("Dokumen tidak ditemukan")
	}
	if !doc.RetainUntil.IsZero() && time.Now().Before(doc.RetainUntil) {
		return apperrors.NewConflict(fmt.Sprintf("Dokumen terkunci kebijakan retensi arsip 5 tahun hingga %s", doc.RetainUntil.Format("2006-01-02")))
	}
	if err := db.WithContext(ctx).Delete(&doc).Error; err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus dokumen")
	}
	attachment.Discard(ctx, h.store, doc.StorageKey)
	return response.OK(c, "Dokumen berhasil dihapus", nil)
}
