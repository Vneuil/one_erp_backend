package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(&domain.BackupJob{}, &domain.BackupSetting{}, &domain.RestoreJob{})
}

type backupRepository struct {
	db *gorm.DB
}

func NewBackupRepository(db *gorm.DB) domain.BackupRepository {
	return &backupRepository{db: db}
}

func applyScopeCompanyFilter(tx *gorm.DB, companyID *uuid.UUID, scope domain.BackupScope) *gorm.DB {
	tx = tx.Where("scope = ?", scope)
	if companyID == nil {
		return tx.Where("company_id IS NULL")
	}
	return tx.Where("company_id = ?", *companyID)
}

func (r *backupRepository) CreateJob(ctx context.Context, job *domain.BackupJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

func (r *backupRepository) UpdateJob(ctx context.Context, job *domain.BackupJob) error {
	return r.db.WithContext(ctx).Save(job).Error
}

func (r *backupRepository) GetJobByID(ctx context.Context, id uuid.UUID) (*domain.BackupJob, error) {
	var job domain.BackupJob
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&job).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &job, nil
}

func (r *backupRepository) ListJobs(ctx context.Context, filter domain.JobListFilter) ([]domain.BackupJob, int64, error) {
	tx := r.db.WithContext(ctx).Model(&domain.BackupJob{})
	if filter.IncludeControlPlane {
		tx = tx.Where("(company_id = ? OR scope = ?)", filter.CompanyID, domain.BackupScopeControlPlane)
	} else {
		tx = tx.Where("company_id = ?", filter.CompanyID)
	}
	if filter.Status != "" {
		tx = tx.Where("status = ?", filter.Status)
	}
	if filter.Scope != "" {
		tx = tx.Where("scope = ?", filter.Scope)
	}
	if filter.TriggerType != "" {
		tx = tx.Where("trigger_type = ?", filter.TriggerType)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	perPage := filter.PerPage
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}

	var jobs []domain.BackupJob
	err := tx.Order("started_at DESC").
		Offset((page - 1) * perPage).
		Limit(perPage).
		Find(&jobs).Error
	return jobs, total, err
}

func (r *backupRepository) GetLastSuccessJob(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope) (*domain.BackupJob, error) {
	var job domain.BackupJob
	tx := applyScopeCompanyFilter(r.db.WithContext(ctx), companyID, scope).
		Where("status = ?", domain.BackupStatusSuccess).
		Order("started_at DESC")
	err := tx.First(&job).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &job, nil
}

func (r *backupRepository) GetAggregateStats(ctx context.Context, companyID uuid.UUID) (int64, int64, error) {
	var res struct {
		Count      int64
		TotalBytes int64
	}
	err := r.db.WithContext(ctx).Model(&domain.BackupJob{}).
		Select("COUNT(*) AS count, COALESCE(SUM(size_bytes), 0) AS total_bytes").
		Where("status = ? AND (company_id = ? OR scope = ?)", domain.BackupStatusSuccess, companyID, domain.BackupScopeControlPlane).
		Scan(&res).Error
	return res.Count, res.TotalBytes, err
}

func (r *backupRepository) HasScheduledRunSince(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope, sinceUTC time.Time) (bool, error) {
	var count int64
	err := applyScopeCompanyFilter(r.db.WithContext(ctx).Model(&domain.BackupJob{}), companyID, scope).
		Where("trigger_type = ? AND started_at >= ? AND (status IN ? OR (status = ? AND started_at >= ?))",
			domain.BackupTriggerScheduled,
			sinceUTC,
			[]domain.BackupStatus{domain.BackupStatusRunning, domain.BackupStatusSuccess},
			domain.BackupStatusFailed,
			time.Now().Add(-domain.ScheduledRetryDelay),
		).
		Count(&count).Error
	return count > 0, err
}

func (r *backupRepository) ListSuccessJobsDesc(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope) ([]domain.BackupJob, error) {
	var jobs []domain.BackupJob
	err := applyScopeCompanyFilter(r.db.WithContext(ctx), companyID, scope).
		Where("status = ?", domain.BackupStatusSuccess).
		Order("started_at DESC").
		Find(&jobs).Error
	return jobs, err
}

func (r *backupRepository) GetSetting(ctx context.Context, companyID uuid.UUID) (*domain.BackupSetting, error) {
	var setting domain.BackupSetting
	err := r.db.WithContext(ctx).Where("company_id = ?", companyID).First(&setting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &setting, nil
}

func (r *backupRepository) SaveSetting(ctx context.Context, setting *domain.BackupSetting) error {
	return r.db.WithContext(ctx).Save(setting).Error
}

func (r *backupRepository) CreateRestoreJob(ctx context.Context, job *domain.RestoreJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

func (r *backupRepository) UpdateRestoreJob(ctx context.Context, job *domain.RestoreJob) error {
	return r.db.WithContext(ctx).Save(job).Error
}

func (r *backupRepository) GetRestoreJobByID(ctx context.Context, id uuid.UUID) (*domain.RestoreJob, error) {
	var job domain.RestoreJob
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&job).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &job, nil
}

func (r *backupRepository) ListRestoreJobs(ctx context.Context, companyID uuid.UUID, page, perPage int) ([]domain.RestoreJob, int64, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	tx := r.db.WithContext(ctx).Model(&domain.RestoreJob{}).Where("company_id = ?", companyID)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var jobs []domain.RestoreJob
	err := tx.Order("started_at DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&jobs).Error
	return jobs, total, err
}
