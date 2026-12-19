package infrastructure

import (
	"context"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/google/uuid"
)

// ─── MPN: Liquid Sugar Cooling Log (QC-051-MPN) ───────────────────────────────

func (r *qcRepository) CreateLiquidSugarCoolingLog(ctx context.Context, log *domain.LiquidSugarCoolingLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *qcRepository) GetLiquidSugarCoolingLogByID(ctx context.Context, id uuid.UUID) (*domain.LiquidSugarCoolingLog, error) {
	var item domain.LiquidSugarCoolingLog
	if err := r.db.WithContext(ctx).First(&item, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *qcRepository) ListLiquidSugarCoolingLogs(ctx context.Context, month string, batchNo string) ([]domain.LiquidSugarCoolingLog, error) {
	var logs []domain.LiquidSugarCoolingLog
	q := r.db.WithContext(ctx).Model(&domain.LiquidSugarCoolingLog{})
	if month != "" {
		q = q.Where("check_month = ?", month)
	}
	if batchNo != "" {
		q = q.Where("batch_no = ?", batchNo)
	}
	err := q.Order("check_date DESC, created_at DESC").Find(&logs).Error
	return logs, err
}

func (r *qcRepository) UpdateLiquidSugarCoolingLog(ctx context.Context, log *domain.LiquidSugarCoolingLog) error {
	return r.db.WithContext(ctx).Save(log).Error
}

func (r *qcRepository) DeleteLiquidSugarCoolingLog(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.LiquidSugarCoolingLog{}, "id = ?", id).Error
}

// ─── Drum Closure Monitoring Log (QC-052-MPD) ─────────────────────────────────

func (r *qcRepository) CreateDrumClosureLog(ctx context.Context, log *domain.DrumClosureMonitoringLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *qcRepository) GetDrumClosureLogByID(ctx context.Context, id uuid.UUID) (*domain.DrumClosureMonitoringLog, error) {
	var item domain.DrumClosureMonitoringLog
	if err := r.db.WithContext(ctx).First(&item, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *qcRepository) ListDrumClosureLogs(ctx context.Context, month string, batchNo string) ([]domain.DrumClosureMonitoringLog, error) {
	var logs []domain.DrumClosureMonitoringLog
	q := r.db.WithContext(ctx).Model(&domain.DrumClosureMonitoringLog{})
	if month != "" {
		q = q.Where("check_month = ?", month)
	}
	if batchNo != "" {
		q = q.Where("batch_no = ?", batchNo)
	}
	err := q.Order("check_date DESC, created_at DESC").Find(&logs).Error
	return logs, err
}

func (r *qcRepository) UpdateDrumClosureLog(ctx context.Context, log *domain.DrumClosureMonitoringLog) error {
	return r.db.WithContext(ctx).Save(log).Error
}

func (r *qcRepository) DeleteDrumClosureLog(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.DrumClosureMonitoringLog{}, "id = ?", id).Error
}

// ─── CPA: Equipment Cleaning Log (PRO-008-CPA) ───────────────────────────────

func (r *qcRepository) CreateEquipmentCleaningLog(ctx context.Context, log *domain.EquipmentCleaningLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *qcRepository) GetEquipmentCleaningLogByID(ctx context.Context, id uuid.UUID) (*domain.EquipmentCleaningLog, error) {
	var item domain.EquipmentCleaningLog
	if err := r.db.WithContext(ctx).First(&item, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *qcRepository) ListEquipmentCleaningLogs(ctx context.Context, month string, room string, equipmentName string) ([]domain.EquipmentCleaningLog, error) {
	var logs []domain.EquipmentCleaningLog
	q := r.db.WithContext(ctx).Model(&domain.EquipmentCleaningLog{})
	if month != "" {
		q = q.Where("check_month = ?", month)
	}
	if room != "" {
		q = q.Where("room = ?", room)
	}
	if equipmentName != "" {
		q = q.Where("equipment_name = ?", equipmentName)
	}
	err := q.Order("check_date DESC, created_at DESC").Find(&logs).Error
	return logs, err
}

func (r *qcRepository) UpdateEquipmentCleaningLog(ctx context.Context, log *domain.EquipmentCleaningLog) error {
	return r.db.WithContext(ctx).Save(log).Error
}

func (r *qcRepository) DeleteEquipmentCleaningLog(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.EquipmentCleaningLog{}, "id = ?", id).Error
}
