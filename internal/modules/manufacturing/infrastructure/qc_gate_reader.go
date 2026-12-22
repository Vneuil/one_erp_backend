package infrastructure

import (
	"context"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type gormQCGateReader struct {
	db *gorm.DB
}

// NewQCGateReader queries the active tenant DB directly for QC/QA compliance gates without circular imports.
func NewQCGateReader(db *gorm.DB) application.QCGateReader {
	return &gormQCGateReader{db: db}
}

func (r *gormQCGateReader) CheckPreOpSanitationForDate(ctx context.Context, checkDate string) error {
	if r.db == nil {
		return nil
	}
	date := strings.TrimSpace(checkDate)
	if len(date) >= 10 {
		date = date[:10]
	}
	if date == "" {
		return nil
	}
	var count int64
	err := r.db.WithContext(ctx).
		Table("qc_preop_sanitation_checks").
		Where("deleted_at IS NULL AND check_date = ? AND status = ?", date, "approved").
		Count(&count).Error
	if err != nil {
		return apperrors.NewInternal(err, "gagal memverifikasi checklist pra-operasi (PRO-006-SSO)")
	}
	if count == 0 {
		return apperrors.NewBadRequest(fmt.Sprintf("Checklist Sarana Pra-Operasi (PRO-006-SSO) belum berstatus approved untuk tanggal %s", date))
	}
	return nil
}

func (r *gormQCGateReader) VerifyInspectionPassed(ctx context.Context, inspectionID uuid.UUID) error {
	if r.db == nil || inspectionID == uuid.Nil {
		return nil
	}
	var row struct {
		OverallStatus string `gorm:"column:overall_status"`
		IsVoided      bool   `gorm:"column:is_voided"`
	}
	err := r.db.WithContext(ctx).
		Table("qc_inspections").
		Select("overall_status, is_voided").
		Where("id = ? AND deleted_at IS NULL", inspectionID).
		Take(&row).Error
	if err != nil {
		return apperrors.NewBadRequest("Inspeksi QC yang ditautkan tidak ditemukan")
	}
	if row.IsVoided {
		return apperrors.NewBadRequest("Inspeksi QC telah di-void dan tidak dapat digunakan untuk meloloskan tahap produksi")
	}
	if !strings.EqualFold(row.OverallStatus, "passed") {
		return apperrors.NewBadRequest(fmt.Sprintf("Inspeksi QC berstatus '%s', harus 'passed' untuk meloloskan tahap produksi", row.OverallStatus))
	}
	return nil
}

func (r *gormQCGateReader) CheckBatchReleaseGates(ctx context.Context, batchNo string, productionOrderID *uuid.UUID) error {
	if r.db == nil {
		return nil
	}
	batch := strings.TrimSpace(batchNo)
	if batch == "" && (productionOrderID == nil || *productionOrderID == uuid.Nil) {
		return nil
	}

	if batch != "" {
		var failedVMD int64
		if err := r.db.WithContext(ctx).
			Table("qc_metal_detector_verification_logs").
			Where("deleted_at IS NULL AND batch_no = ? AND overall_status <> ?", batch, "passed").
			Count(&failedVMD).Error; err != nil {
			return apperrors.NewInternal(err, "gagal mengecek gate VMD")
		}
		if failedVMD > 0 {
			return apperrors.NewBadRequest(fmt.Sprintf("Gate Release ditolak: Batch %s memiliki verifikasi Metal Detector (VMD) yang belum lolos", batch))
		}
	}

	var failedPJD int64
	pjdQ := r.db.WithContext(ctx).Table("qc_finished_goods_inspection_logs").Where("deleted_at IS NULL AND (inspection_decision = ? OR is_moisture_standard = ?)", "ditolak", false)
	if batch != "" && productionOrderID != nil {
		pjdQ = pjdQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
	} else if batch != "" {
		pjdQ = pjdQ.Where("batch_no = ?", batch)
	} else {
		pjdQ = pjdQ.Where("production_order_id = ?", *productionOrderID)
	}
	if err := pjdQ.Count(&failedPJD).Error; err != nil {
		return apperrors.NewInternal(err, "gagal mengecek gate PJD")
	}
	if failedPJD > 0 {
		return apperrors.NewBadRequest(fmt.Sprintf("Gate Release ditolak: Pemeriksaan Produk Jadi (PJD) batch %s ditolak atau kadar air > 2.0%%", batch))
	}

	var failedPJC int64
	pjcQ := r.db.WithContext(ctx).Table("qc_liquid_sugar_finished_goods_logs").Where("deleted_at IS NULL AND inspection_decision = ?", "ditolak")
	if batch != "" && productionOrderID != nil {
		pjcQ = pjcQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
	} else if batch != "" {
		pjcQ = pjcQ.Where("batch_no = ?", batch)
	} else {
		pjcQ = pjcQ.Where("production_order_id = ?", *productionOrderID)
	}
	if err := pjcQ.Count(&failedPJC).Error; err != nil {
		return apperrors.NewInternal(err, "gagal mengecek gate PJC")
	}
	if failedPJC > 0 {
		return apperrors.NewBadRequest(fmt.Sprintf("Gate Release ditolak: Produk Jadi Gula Cair (PJC) batch %s berstatus ditolak", batch))
	}

	var failedInsp int64
	inspQ := r.db.WithContext(ctx).Table("qc_inspections").Where("deleted_at IS NULL AND is_voided = ? AND overall_status IN ?", false, []string{"failed", "rejected", "quarantine"})
	if batch != "" && productionOrderID != nil {
		inspQ = inspQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
	} else if batch != "" {
		inspQ = inspQ.Where("batch_no = ?", batch)
	} else {
		inspQ = inspQ.Where("production_order_id = ?", *productionOrderID)
	}
	if err := inspQ.Count(&failedInsp).Error; err != nil {
		return apperrors.NewInternal(err, "gagal mengecek gate inspeksi QC")
	}
	if failedInsp > 0 {
		return apperrors.NewBadRequest("Gate Release ditolak: Terdapat inspeksi QC gagal/karantina pada batch atau production order ini")
	}

	var passedPJD, passedPJC, passedInsp int64
	pjdPassQ := r.db.WithContext(ctx).Table("qc_finished_goods_inspection_logs").Where("deleted_at IS NULL AND inspection_decision = ? AND is_moisture_standard = ?", "lolos", true)
	pjcPassQ := r.db.WithContext(ctx).Table("qc_liquid_sugar_finished_goods_logs").Where("deleted_at IS NULL AND inspection_decision = ?", "lolos")
	inspPassQ := r.db.WithContext(ctx).Table("qc_inspections").Where("deleted_at IS NULL AND is_voided = ? AND overall_status = ?", false, "passed")
	if batch != "" && productionOrderID != nil {
		pjdPassQ = pjdPassQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
		pjcPassQ = pjcPassQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
		inspPassQ = inspPassQ.Where("(batch_no = ? OR production_order_id = ?)", batch, *productionOrderID)
	} else if batch != "" {
		pjdPassQ = pjdPassQ.Where("batch_no = ?", batch)
		pjcPassQ = pjcPassQ.Where("batch_no = ?", batch)
		inspPassQ = inspPassQ.Where("batch_no = ?", batch)
	} else {
		pjdPassQ = pjdPassQ.Where("production_order_id = ?", *productionOrderID)
		pjcPassQ = pjcPassQ.Where("production_order_id = ?", *productionOrderID)
		inspPassQ = inspPassQ.Where("production_order_id = ?", *productionOrderID)
	}
	_ = pjdPassQ.Count(&passedPJD).Error
	_ = pjcPassQ.Count(&passedPJC).Error
	_ = inspPassQ.Count(&passedInsp).Error
	// S2-19: PJD reference is temporarily optional so LST creation/printing does not error when PJD is absent.
	// Explicit REJECTED PJD/PJC/QCInspection or FAILED VMD above still blocks release.
	_, _, _ = passedPJD, passedPJC, passedInsp
	return nil
}
