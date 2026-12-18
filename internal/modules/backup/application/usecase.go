package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	minSafetyFloorSuccessJobs = 3
	streamCopyBufSize         = 32 * 1024
)

var sanitizeCodeRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
var scheduleTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

type CompanyLookupFunc func(ctx context.Context, companyID uuid.UUID) (code string, name string)

type RunBackupDTO struct {
	IncludeControlPlane *bool `json:"includeControlPlane"`
}

type RestoreFromR2DTO struct {
	BackupJobID string `json:"backupJobId"`
	ConfirmText string `json:"confirmText"`
}

type UpdateSettingDTO struct {
	Enabled             *bool   `json:"enabled"`
	ScheduleTime        *string `json:"scheduleTime"`
	Timezone            *string `json:"timezone"`
	RetentionDays       *int    `json:"retentionDays"`
	IncludeControlPlane *bool   `json:"includeControlPlane"`
}

type BackupStatusDTO struct {
	StorageEnabled         bool                 `json:"storageEnabled"`
	StorageProvider        string               `json:"storageProvider"`
	BucketName             string               `json:"bucketName"`
	Prefix                 string               `json:"prefix"`
	PGDumpAvailable        bool                 `json:"pgDumpAvailable"`
	PGDumpVersion          string               `json:"pgDumpVersion,omitempty"`
	PGDumpError            string               `json:"pgDumpError,omitempty"`
	PSQLAvailable          bool                 `json:"psqlAvailable"`
	PSQLVersion            string               `json:"psqlVersion,omitempty"`
	PSQLError              string               `json:"psqlError,omitempty"`
	IsRestoring            bool                 `json:"isRestoring"`
	MaxRestoreMB           int64                `json:"maxRestoreMB"`
	Setting                domain.BackupSetting `json:"setting"`
	LastTenantBackup       *domain.BackupJob    `json:"lastTenantBackup,omitempty"`
	LastControlPlaneBackup *domain.BackupJob    `json:"lastControlPlaneBackup,omitempty"`
	TotalSuccessCount      int64                `json:"totalSuccessCount"`
	TotalSizeBytes         int64                `json:"totalSizeBytes"`
	NextScheduledRun       *time.Time           `json:"nextScheduledRun,omitempty"`
	RunningDatabases       []string             `json:"runningDatabases,omitempty"`
}

type BackupJobListDTO struct {
	Jobs    []domain.BackupJob `json:"jobs"`
	Total   int64              `json:"total"`
	Page    int                `json:"page"`
	PerPage int                `json:"perPage"`
}

type RestoreJobListDTO struct {
	Jobs    []domain.RestoreJob `json:"jobs"`
	Total   int64               `json:"total"`
	Page    int                 `json:"page"`
	PerPage int                 `json:"perPage"`
}

type PruneResultDTO struct {
	PrunedCount int `json:"prunedCount"`
}

type BackupUseCase interface {
	GetStatus(ctx context.Context, companyID uuid.UUID) (*BackupStatusDTO, error)
	ListJobs(ctx context.Context, filter domain.JobListFilter) (*BackupJobListDTO, error)
	ListRestoreJobs(ctx context.Context, companyID uuid.UUID, page, perPage int) (*RestoreJobListDTO, error)
	GetSetting(ctx context.Context, companyID uuid.UUID) (*domain.BackupSetting, error)
	UpdateSetting(ctx context.Context, companyID uuid.UUID, dto UpdateSettingDTO, actorName string) (*domain.BackupSetting, error)
	TriggerManualBackup(ctx context.Context, companyID uuid.UUID, dto RunBackupDTO, actorID uuid.UUID, actorName string) ([]domain.BackupJob, error)
	TriggerRestoreFromR2(ctx context.Context, companyID uuid.UUID, dto RestoreFromR2DTO, actorID uuid.UUID, actorName string) (*domain.RestoreJob, error)
	TriggerRestoreFromFile(ctx context.Context, companyID uuid.UUID, tmpPath, fileName string, sizeBytes int64, sha256Hex string, isGzip bool, confirmText string, actorID uuid.UUID, actorName string) (*domain.RestoreJob, error)
	DownloadBackup(ctx context.Context, companyID, jobID uuid.UUID) (io.ReadCloser, int64, string, error)
	DeleteBackup(ctx context.Context, companyID, jobID uuid.UUID) error
	PruneAllScopes(ctx context.Context, companyID uuid.UUID) (*PruneResultDTO, error)
	RunBackupSync(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope, dbName string, trigger domain.BackupTrigger, actorID *uuid.UUID, actorName string) (*domain.BackupJob, error)
	RunScheduledTick(ctx context.Context, now time.Time)
}

type backupUseCase struct {
	repo          domain.BackupRepository
	store         storage.StreamStorage
	dumper        domain.Dumper
	restorer      domain.Restorer
	lifecycle     domain.TenantLifecycleController
	dbCfg         config.DatabaseConfig
	backupCfg     config.BackupConfig
	tenantRepo    tenantDomain.TenantDatabaseRepository
	companyLookup CompanyLookupFunc

	mu         sync.Mutex
	running    map[string]bool
	heavyOpSem chan struct{}
}

func NewBackupUseCase(
	repo domain.BackupRepository,
	store storage.StreamStorage,
	dumper domain.Dumper,
	restorer domain.Restorer,
	lifecycle domain.TenantLifecycleController,
	dbCfg config.DatabaseConfig,
	backupCfg config.BackupConfig,
	tenantRepo tenantDomain.TenantDatabaseRepository,
	companyLookup CompanyLookupFunc,
) BackupUseCase {
	return &backupUseCase{
		repo:          repo,
		store:         store,
		dumper:        dumper,
		restorer:      restorer,
		lifecycle:     lifecycle,
		dbCfg:         dbCfg,
		backupCfg:     backupCfg,
		tenantRepo:    tenantRepo,
		companyLookup: companyLookup,
		running:       make(map[string]bool),
		heavyOpSem:    make(chan struct{}, 1),
	}
}

func (uc *backupUseCase) effectivePrefix() string {
	p := strings.Trim(strings.TrimSpace(uc.backupCfg.R2Prefix), "/")
	if p == "" {
		return "backups"
	}
	return p
}

func (uc *backupUseCase) maxRestoreMB() int64 {
	if uc.backupCfg.MaxRestoreMB > 0 {
		return uc.backupCfg.MaxRestoreMB
	}
	return 256
}

func (uc *backupUseCase) effectiveSetting(ctx context.Context, companyID uuid.UUID) (domain.BackupSetting, error) {
	saved, err := uc.repo.GetSetting(ctx, companyID)
	if err != nil {
		return domain.BackupSetting{}, err
	}
	if saved != nil {
		if saved.RetentionDays < 7 {
			saved.RetentionDays = 90
		}
		if saved.ScheduleTime == "" {
			saved.ScheduleTime = "02:00"
		}
		if saved.Timezone == "" {
			saved.Timezone = "Asia/Jakarta"
		}
		return *saved, nil
	}

	retDays := uc.backupCfg.RetentionDays
	if retDays < 7 {
		retDays = 90
	}
	sched := strings.TrimSpace(uc.backupCfg.ScheduleTime)
	if !scheduleTimeRe.MatchString(sched) {
		sched = "02:00"
	}
	tz := strings.TrimSpace(uc.backupCfg.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	return domain.BackupSetting{
		CompanyID:           companyID,
		Enabled:             uc.backupCfg.Enabled,
		ScheduleTime:        sched,
		Timezone:            tz,
		RetentionDays:       retDays,
		IncludeControlPlane: uc.backupCfg.IncludeControlPlane,
	}, nil
}

func (uc *backupUseCase) GetSetting(ctx context.Context, companyID uuid.UUID) (*domain.BackupSetting, error) {
	s, err := uc.effectiveSetting(ctx, companyID)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (uc *backupUseCase) UpdateSetting(ctx context.Context, companyID uuid.UUID, dto UpdateSettingDTO, actorName string) (*domain.BackupSetting, error) {
	existing, err := uc.repo.GetSetting(ctx, companyID)
	if err != nil {
		return nil, err
	}
	var target domain.BackupSetting
	if existing != nil {
		target = *existing
	} else {
		def, err := uc.effectiveSetting(ctx, companyID)
		if err != nil {
			return nil, err
		}
		target = def
		target.ID = uuid.New()
		target.CompanyID = companyID
	}

	if dto.Enabled != nil {
		target.Enabled = *dto.Enabled
	}
	if dto.ScheduleTime != nil {
		tStr := strings.TrimSpace(*dto.ScheduleTime)
		if !scheduleTimeRe.MatchString(tStr) {
			return nil, apperrors.NewBadRequest("Format jam jadwal harus HH:MM (00:00 s/d 23:59)")
		}
		target.ScheduleTime = tStr
	}
	if dto.Timezone != nil {
		tz := strings.TrimSpace(*dto.Timezone)
		if tz == "" {
			tz = "Asia/Jakarta"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, apperrors.NewBadRequest("Zona waktu tidak valid: " + tz)
		}
		target.Timezone = tz
	}
	if dto.RetentionDays != nil {
		if *dto.RetentionDays < 7 || *dto.RetentionDays > 365 {
			return nil, apperrors.NewBadRequest("Retensi backup harus antara 7 hingga 365 hari")
		}
		target.RetentionDays = *dto.RetentionDays
	}
	if dto.IncludeControlPlane != nil {
		target.IncludeControlPlane = *dto.IncludeControlPlane
	}
	target.UpdatedBy = actorName

	if err := uc.repo.SaveSetting(ctx, &target); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan pengaturan backup")
	}
	return &target, nil
}

func (uc *backupUseCase) GetStatus(ctx context.Context, companyID uuid.UUID) (*BackupStatusDTO, error) {
	setting, err := uc.effectiveSetting(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat pengaturan backup")
	}

	lastTenant, err := uc.repo.GetLastSuccessJob(ctx, &companyID, domain.BackupScopeTenant)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat backup tenant")
	}
	lastCP, err := uc.repo.GetLastSuccessJob(ctx, nil, domain.BackupScopeControlPlane)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat backup sistem")
	}
	count, totalBytes, err := uc.repo.GetAggregateStats(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menghitung statistik backup")
	}

	pgVer, pgErr := uc.dumper.CheckAvailable()
	var pgErrMsg string
	if pgErr != nil {
		pgErrMsg = pgErr.Error()
	}

	var psqlVer, psqlErrMsg string
	psqlAvailable := false
	if uc.restorer != nil {
		v, rErr := uc.restorer.CheckAvailable()
		if rErr != nil {
			psqlErrMsg = rErr.Error()
		} else {
			psqlAvailable = true
			psqlVer = v
		}
	}

	isRestoring := false
	if uc.lifecycle != nil {
		isRestoring = uc.lifecycle.IsRestoring(companyID)
	}

	var nextRun *time.Time
	if setting.Enabled {
		if t := computeNextRun(setting.ScheduleTime, setting.Timezone, time.Now()); !t.IsZero() {
			nextRun = &t
		}
	}

	uc.mu.Lock()
	var runningDBs []string
	for k, v := range uc.running {
		if v {
			runningDBs = append(runningDBs, k)
		}
	}
	uc.mu.Unlock()

	return &BackupStatusDTO{
		StorageEnabled:         uc.store != nil && uc.store.Enabled(),
		StorageProvider:        uc.storageProvider(),
		BucketName:             uc.storageBucket(),
		Prefix:                 uc.effectivePrefix(),
		PGDumpAvailable:        pgErr == nil,
		PGDumpVersion:          pgVer,
		PGDumpError:            pgErrMsg,
		PSQLAvailable:          psqlAvailable,
		PSQLVersion:            psqlVer,
		PSQLError:              psqlErrMsg,
		IsRestoring:            isRestoring,
		MaxRestoreMB:           uc.maxRestoreMB(),
		Setting:                setting,
		LastTenantBackup:       lastTenant,
		LastControlPlaneBackup: lastCP,
		TotalSuccessCount:      count,
		TotalSizeBytes:         totalBytes,
		NextScheduledRun:       nextRun,
		RunningDatabases:       runningDBs,
	}, nil
}

func (uc *backupUseCase) ListJobs(ctx context.Context, filter domain.JobListFilter) (*BackupJobListDTO, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PerPage <= 0 || filter.PerPage > 100 {
		filter.PerPage = 20
	}
	jobs, total, err := uc.repo.ListJobs(ctx, filter)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat backup")
	}
	return &BackupJobListDTO{
		Jobs:    jobs,
		Total:   total,
		Page:    filter.Page,
		PerPage: filter.PerPage,
	}, nil
}

func (uc *backupUseCase) ListRestoreJobs(ctx context.Context, companyID uuid.UUID, page, perPage int) (*RestoreJobListDTO, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 100 {
		perPage = 20
	}
	jobs, total, err := uc.repo.ListRestoreJobs(ctx, companyID, page, perPage)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat restore")
	}
	return &RestoreJobListDTO{
		Jobs:    jobs,
		Total:   total,
		Page:    page,
		PerPage: perPage,
	}, nil
}

func (uc *backupUseCase) TriggerManualBackup(
	ctx context.Context,
	companyID uuid.UUID,
	dto RunBackupDTO,
	actorID uuid.UUID,
	actorName string,
) ([]domain.BackupJob, error) {
	if uc.store == nil || !uc.store.Enabled() {
		return nil, apperrors.NewBadRequest("Penyimpanan R2/lokal belum dikonfigurasi pada server")
	}
	if _, err := uc.dumper.CheckAvailable(); err != nil {
		return nil, apperrors.NewBadRequest(err.Error())
	}
	if !uc.tryAcquireHeavyOp() {
		return nil, apperrors.NewConflict("Proses backup atau restore lain sedang berjalan. Mohon tunggu hingga selesai.")
	}

	td, err := uc.tenantRepo.GetByCompanyID(ctx, companyID)
	if err != nil {
		uc.releaseHeavyOp()
		return nil, apperrors.NewInternal(err, "Gagal mencari database perusahaan")
	}
	if td == nil || strings.TrimSpace(td.DatabaseName) == "" {
		uc.releaseHeavyOp()
		return nil, apperrors.NewBadRequest("Database tenant perusahaan belum tersedia")
	}

	setting, err := uc.effectiveSetting(ctx, companyID)
	if err != nil {
		uc.releaseHeavyOp()
		return nil, apperrors.NewInternal(err, "Gagal memuat pengaturan backup")
	}
	includeCP := setting.IncludeControlPlane
	if dto.IncludeControlPlane != nil {
		includeCP = *dto.IncludeControlPlane
	}

	type targetSpec struct {
		companyID *uuid.UUID
		scope     domain.BackupScope
		dbName    string
	}

	targets := []targetSpec{
		{companyID: &companyID, scope: domain.BackupScopeTenant, dbName: td.DatabaseName},
	}
	if includeCP && strings.TrimSpace(uc.dbCfg.DBName) != "" && uc.dbCfg.DBName != td.DatabaseName {
		targets = append(targets, targetSpec{
			companyID: nil,
			scope:     domain.BackupScopeControlPlane,
			dbName:    uc.dbCfg.DBName,
		})
	}

	locked := make([]string, 0, len(targets))
	releaseAll := func() {
		uc.mu.Lock()
		for _, dbName := range locked {
			delete(uc.running, dbName)
		}
		uc.mu.Unlock()
		uc.releaseHeavyOp()
	}

	for _, t := range targets {
		if !uc.tryAcquireLock(t.dbName) {
			releaseAll()
			return nil, apperrors.NewConflict(fmt.Sprintf("Backup database %s sedang berjalan", t.dbName))
		}
		locked = append(locked, t.dbName)
	}

	var jobs []domain.BackupJob
	for _, t := range targets {
		job := uc.newRunningJob(t.companyID, t.scope, t.dbName, domain.BackupTriggerManual, &actorID, actorName, time.Now())
		if err := uc.repo.CreateJob(ctx, &job); err != nil {
			releaseAll()
			return nil, apperrors.NewInternal(err, "Gagal membuat catatan proses backup")
		}
		jobs = append(jobs, job)
	}

	go func(createdJobs []domain.BackupJob, retDays int, cid uuid.UUID, incCP bool) {
		defer releaseAll()
		bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()

		for i := range createdJobs {
			job := createdJobs[i]
			uc.executeJob(bgCtx, &job)
		}
		if _, err := uc.pruneScope(bgCtx, &cid, domain.BackupScopeTenant, retDays); err != nil {
			slog.Warn("backup pruning failed (tenant)", "companyId", cid, "error", err)
		}
		if incCP {
			if _, err := uc.pruneScope(bgCtx, nil, domain.BackupScopeControlPlane, retDays); err != nil {
				slog.Warn("backup pruning failed (control_plane)", "error", err)
			}
		}
	}(jobs, setting.RetentionDays, companyID, includeCP)

	return jobs, nil
}

func (uc *backupUseCase) RunBackupSync(
	ctx context.Context,
	companyID *uuid.UUID,
	scope domain.BackupScope,
	dbName string,
	trigger domain.BackupTrigger,
	actorID *uuid.UUID,
	actorName string,
) (*domain.BackupJob, error) {
	if !uc.acquireHeavyOp(ctx) {
		return nil, apperrors.NewConflict("Proses backup atau restore lain sedang berjalan")
	}
	defer uc.releaseHeavyOp()
	return uc.runBackupSyncLocked(ctx, companyID, scope, dbName, trigger, actorID, actorName)
}

func (uc *backupUseCase) runBackupSyncLocked(
	ctx context.Context,
	companyID *uuid.UUID,
	scope domain.BackupScope,
	dbName string,
	trigger domain.BackupTrigger,
	actorID *uuid.UUID,
	actorName string,
) (*domain.BackupJob, error) {
	if uc.store == nil || !uc.store.Enabled() {
		return nil, apperrors.NewBadRequest("Penyimpanan R2/lokal belum dikonfigurasi")
	}
	if !uc.tryAcquireLock(dbName) {
		return nil, apperrors.NewConflict(fmt.Sprintf("Backup database %s sedang berjalan", dbName))
	}
	defer uc.releaseLock(dbName)

	job := uc.newRunningJob(companyID, scope, dbName, trigger, actorID, actorName, time.Now())
	if err := uc.repo.CreateJob(ctx, &job); err != nil {
		return nil, err
	}
	uc.executeJob(ctx, &job)
	return &job, nil
}

func (uc *backupUseCase) executeJob(ctx context.Context, job *domain.BackupJob) {
	failJob := func(err error) {
		now := time.Now().UTC()
		job.Status = domain.BackupStatusFailed
		job.ErrorMessage = err.Error()
		job.DurationMs = now.Sub(job.StartedAt).Milliseconds()
		job.CompletedAt = &now
		if saveErr := uc.repo.UpdateJob(ctx, job); saveErr != nil {
			slog.Error("failed to persist failed backup job status", "jobId", job.ID, "error", saveErr)
		}
	}

	tmpPath, sizeBytes, sha256Hex, err := uc.dumper.DumpGzipToFile(ctx, uc.dbCfg, job.DatabaseName)
	if err != nil {
		failJob(err)
		return
	}
	defer os.Remove(tmpPath)

	f, err := os.Open(tmpPath)
	if err != nil {
		failJob(fmt.Errorf("gagal membuka file backup sementara: %w", err))
		return
	}
	defer f.Close()

	if _, err := uc.store.UploadStream(ctx, job.ObjectKey, f, sizeBytes, "application/gzip"); err != nil {
		failJob(err)
		return
	}

	now := time.Now().UTC()
	job.Status = domain.BackupStatusSuccess
	job.SizeBytes = sizeBytes
	job.SHA256 = sha256Hex
	job.ErrorMessage = ""
	job.DurationMs = now.Sub(job.StartedAt).Milliseconds()
	job.CompletedAt = &now

	if err := uc.repo.UpdateJob(ctx, job); err != nil {
		slog.Error("failed to persist successful backup job", "jobId", job.ID, "error", err)
	}
}

func (uc *backupUseCase) prepareRestore(ctx context.Context, companyID uuid.UUID, confirmText string) (*tenantDomain.TenantDatabase, error) {
	if strings.TrimSpace(confirmText) != "RESTORE" {
		return nil, apperrors.NewBadRequest("Ketik tepat kata RESTORE untuk mengonfirmasi pemulihan database")
	}
	if uc.store == nil || !uc.store.Enabled() {
		return nil, apperrors.NewBadRequest("Penyimpanan R2/lokal belum dikonfigurasi")
	}
	if uc.restorer == nil {
		return nil, apperrors.NewBadRequest("Engine psql restore belum diinisialisasi")
	}
	if _, err := uc.dumper.CheckAvailable(); err != nil {
		return nil, apperrors.NewBadRequest("pg_dump diperlukan untuk backup pengaman sebelum restore: " + err.Error())
	}
	if _, err := uc.restorer.CheckAvailable(); err != nil {
		return nil, apperrors.NewBadRequest(err.Error())
	}
	td, err := uc.tenantRepo.GetByCompanyID(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencari database perusahaan")
	}
	if td == nil || strings.TrimSpace(td.DatabaseName) == "" {
		return nil, apperrors.NewBadRequest("Database tenant perusahaan belum tersedia")
	}
	return td, nil
}

func (uc *backupUseCase) TriggerRestoreFromR2(
	ctx context.Context,
	companyID uuid.UUID,
	dto RestoreFromR2DTO,
	actorID uuid.UUID,
	actorName string,
) (*domain.RestoreJob, error) {
	jobID, err := uuid.Parse(strings.TrimSpace(dto.BackupJobID))
	if err != nil {
		return nil, apperrors.NewBadRequest("ID arsip backup tidak valid")
	}
	sourceJob, err := uc.getAuthorizedJob(ctx, companyID, jobID)
	if err != nil {
		return nil, err
	}
	if sourceJob.Scope != domain.BackupScopeTenant || sourceJob.CompanyID == nil || *sourceJob.CompanyID != companyID {
		return nil, apperrors.NewBadRequest("Restore database sistem utama hanya dapat dilakukan melalui terminal server (SOP CLI) agar layanan tidak terhenti.")
	}
	if sourceJob.Status != domain.BackupStatusSuccess {
		return nil, apperrors.NewBadRequest("Hanya arsip backup yang berstatus Berhasil yang dapat di-restore")
	}

	td, err := uc.prepareRestore(ctx, companyID, dto.ConfirmText)
	if err != nil {
		return nil, err
	}
	if !uc.tryAcquireHeavyOp() {
		return nil, apperrors.NewConflict("Proses backup atau restore lain sedang berjalan. Mohon tunggu hingga selesai.")
	}

	rJob := domain.RestoreJob{
		BaseEntity:        types.BaseEntity{ID: uuid.New()},
		CompanyID:         companyID,
		DatabaseName:      td.DatabaseName,
		Source:            domain.RestoreSourceR2Archive,
		SourceJobID:       &sourceJob.ID,
		SourceFileName:    sourceJob.FileName,
		SourceSizeBytes:   sourceJob.SizeBytes,
		SourceSHA256:      sourceJob.SHA256,
		Status:            domain.BackupStatusRunning,
		TriggeredByUserID: &actorID,
		TriggeredByName:   actorName,
		StartedAt:         time.Now().UTC(),
	}
	if err := uc.repo.CreateRestoreJob(ctx, &rJob); err != nil {
		uc.releaseHeavyOp()
		return nil, apperrors.NewInternal(err, "Gagal mencatat proses restore")
	}

	go func(restoreJob domain.RestoreJob, src domain.BackupJob, aid uuid.UUID, aname string) {
		defer uc.releaseHeavyOp()
		bgCtx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()

		tmpPath, dlSize, dlHash, err := uc.downloadArchiveToTemp(bgCtx, src.ObjectKey)
		if err != nil {
			uc.failRestoreJob(bgCtx, &restoreJob, err)
			return
		}
		defer os.Remove(tmpPath)

		if src.SHA256 != "" && !strings.EqualFold(dlHash, src.SHA256) {
			uc.failRestoreJob(bgCtx, &restoreJob, fmt.Errorf("checksum SHA-256 tidak cocok (ekspektasi %s, aktual %s)", src.SHA256, dlHash))
			return
		}
		restoreJob.SourceSizeBytes = dlSize
		restoreJob.SourceSHA256 = dlHash

		isGz, err := isGzipFile(tmpPath)
		if err != nil {
			uc.failRestoreJob(bgCtx, &restoreJob, err)
			return
		}
		uc.executeRestorePipeline(bgCtx, &restoreJob, tmpPath, isGz, aid, aname)
	}(rJob, *sourceJob, actorID, actorName)

	return &rJob, nil
}

func (uc *backupUseCase) TriggerRestoreFromFile(
	ctx context.Context,
	companyID uuid.UUID,
	tmpPath, fileName string,
	sizeBytes int64,
	sha256Hex string,
	isGzip bool,
	confirmText string,
	actorID uuid.UUID,
	actorName string,
) (*domain.RestoreJob, error) {
	cleanupNow := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}

	td, err := uc.prepareRestore(ctx, companyID, confirmText)
	if err != nil {
		cleanupNow()
		return nil, err
	}
	if !uc.tryAcquireHeavyOp() {
		cleanupNow()
		return nil, apperrors.NewConflict("Proses backup atau restore lain sedang berjalan. Mohon tunggu hingga selesai.")
	}

	rJob := domain.RestoreJob{
		BaseEntity:        types.BaseEntity{ID: uuid.New()},
		CompanyID:         companyID,
		DatabaseName:      td.DatabaseName,
		Source:            domain.RestoreSourceFileUpload,
		SourceFileName:    fileName,
		SourceSizeBytes:   sizeBytes,
		SourceSHA256:      sha256Hex,
		Status:            domain.BackupStatusRunning,
		TriggeredByUserID: &actorID,
		TriggeredByName:   actorName,
		StartedAt:         time.Now().UTC(),
	}
	if err := uc.repo.CreateRestoreJob(ctx, &rJob); err != nil {
		uc.releaseHeavyOp()
		cleanupNow()
		return nil, apperrors.NewInternal(err, "Gagal mencatat proses restore")
	}

	go func(restoreJob domain.RestoreJob, path string, gz bool, aid uuid.UUID, aname string) {
		defer uc.releaseHeavyOp()
		defer os.Remove(path)
		bgCtx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		uc.executeRestorePipeline(bgCtx, &restoreJob, path, gz, aid, aname)
	}(rJob, tmpPath, isGzip, actorID, actorName)

	return &rJob, nil
}

func (uc *backupUseCase) executeRestorePipeline(
	ctx context.Context,
	job *domain.RestoreJob,
	filePath string,
	isGzip bool,
	actorID uuid.UUID,
	actorName string,
) {
	// Step 1: Mandatory pre-restore safety backup to R2 so owner can roll back cleanly.
	safetyJob, err := uc.runBackupSyncLocked(
		ctx,
		&job.CompanyID,
		domain.BackupScopeTenant,
		job.DatabaseName,
		domain.BackupTriggerPreRestore,
		&actorID,
		actorName,
	)
	if err != nil {
		uc.failRestoreJob(ctx, job, fmt.Errorf("backup pengaman sebelum restore gagal: %w", err))
		return
	}
	job.PreRestoreBackupJobID = &safetyJob.ID
	if safetyJob.Status != domain.BackupStatusSuccess {
		uc.failRestoreJob(ctx, job, fmt.Errorf("backup pengaman sebelum restore gagal (%s); database produksi tidak disentuh", safetyJob.ErrorMessage))
		return
	}
	_ = uc.repo.UpdateRestoreJob(ctx, job)

	// Step 2: Place this tenant into brief maintenance mode and drop live pools/connections.
	if uc.lifecycle != nil {
		uc.lifecycle.SetRestoring(job.CompanyID, true)
		defer uc.lifecycle.SetRestoring(job.CompanyID, false)
		uc.lifecycle.Evict(job.CompanyID)
		if err := uc.lifecycle.TerminateConnections(ctx, job.DatabaseName); err != nil {
			slog.Warn("failed to terminate lingering tenant connections prior to restore", "database", job.DatabaseName, "error", err)
		}
	}

	// Step 3: Stream SQL inside a single atomic transaction via psql.
	if err := uc.restorer.RestoreFromFile(ctx, uc.dbCfg, job.DatabaseName, filePath, isGzip); err != nil {
		uc.failRestoreJob(ctx, job, err)
		return
	}

	now := time.Now().UTC()
	job.Status = domain.BackupStatusSuccess
	job.ErrorMessage = ""
	job.DurationMs = now.Sub(job.StartedAt).Milliseconds()
	job.CompletedAt = &now
	if err := uc.repo.UpdateRestoreJob(ctx, job); err != nil {
		slog.Error("failed to persist successful restore job", "restoreJobId", job.ID, "error", err)
	}
}

func (uc *backupUseCase) failRestoreJob(ctx context.Context, job *domain.RestoreJob, err error) {
	now := time.Now().UTC()
	job.Status = domain.BackupStatusFailed
	job.ErrorMessage = err.Error()
	job.DurationMs = now.Sub(job.StartedAt).Milliseconds()
	job.CompletedAt = &now
	if saveErr := uc.repo.UpdateRestoreJob(ctx, job); saveErr != nil {
		slog.Error("failed to persist failed restore job", "restoreJobId", job.ID, "error", saveErr)
	}
}

func (uc *backupUseCase) downloadArchiveToTemp(ctx context.Context, objectKey string) (string, int64, string, error) {
	rc, _, err := uc.store.DownloadStream(ctx, objectKey)
	if err != nil {
		return "", 0, "", fmt.Errorf("gagal mengunduh arsip dari R2: %w", err)
	}
	defer rc.Close()

	tmpFile, err := os.CreateTemp("", "one-erp-restore-dl-*")
	if err != nil {
		return "", 0, "", fmt.Errorf("gagal membuat file sementara restore: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupOnErr := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	mw := io.MultiWriter(tmpFile, hasher)
	written, err := io.CopyBuffer(mw, rc, make([]byte, streamCopyBufSize))
	if err != nil {
		cleanupOnErr()
		return "", 0, "", fmt.Errorf("gagal menyalin stream arsip dari R2: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, "", fmt.Errorf("gagal menutup file sementara restore: %w", err)
	}
	return tmpPath, written, hex.EncodeToString(hasher.Sum(nil)), nil
}

func isGzipFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var hdr [2]byte
	n, err := io.ReadFull(f, hdr[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, err
	}
	return n == 2 && hdr[0] == 0x1f && hdr[1] == 0x8b, nil
}

func (uc *backupUseCase) newRunningJob(
	companyID *uuid.UUID,
	scope domain.BackupScope,
	dbName string,
	trigger domain.BackupTrigger,
	actorID *uuid.UUID,
	actorName string,
	startedAt time.Time,
) domain.BackupJob {
	startedUTC := startedAt.UTC()
	key, fileName := uc.buildObjectKey(companyID, scope, dbName, trigger, startedAt)
	return domain.BackupJob{
		BaseEntity:        types.BaseEntity{ID: uuid.New()},
		CompanyID:         companyID,
		Scope:             scope,
		DatabaseName:      dbName,
		TriggerType:       trigger,
		Status:            domain.BackupStatusRunning,
		StorageProvider:   uc.storageProvider(),
		BucketName:        uc.storageBucket(),
		ObjectKey:         key,
		FileName:          fileName,
		TriggeredByUserID: actorID,
		TriggeredByName:   actorName,
		StartedAt:         startedUTC,
	}
}

func (uc *backupUseCase) buildObjectKey(
	companyID *uuid.UUID,
	scope domain.BackupScope,
	dbName string,
	trigger domain.BackupTrigger,
	t time.Time,
) (objectKey string, fileName string) {
	loc := loadLoc("Asia/Jakarta")
	local := t.In(loc)
	prefix := uc.effectivePrefix()
	safeDB := sanitizeToken(dbName)
	fileName = fmt.Sprintf("%s_%s_%s.sql.gz", local.Format("20060102_150405"), trigger, safeDB)

	if scope == domain.BackupScopeTenant && companyID != nil {
		compSlug := "company"
		if uc.companyLookup != nil {
			if code, _ := uc.companyLookup(context.Background(), *companyID); strings.TrimSpace(code) != "" {
				compSlug = sanitizeToken(code)
			}
		}
		objectKey = fmt.Sprintf(
			"%s/tenants/%s_%s/%s/%s/%s",
			prefix, compSlug, companyID.String(), local.Format("2006"), local.Format("01"), fileName,
		)
		return objectKey, fileName
	}

	objectKey = fmt.Sprintf(
		"%s/control-plane/%s/%s/%s",
		prefix, local.Format("2006"), local.Format("01"), fileName,
	)
	return objectKey, fileName
}

func (uc *backupUseCase) DownloadBackup(ctx context.Context, companyID, jobID uuid.UUID) (io.ReadCloser, int64, string, error) {
	job, err := uc.getAuthorizedJob(ctx, companyID, jobID)
	if err != nil {
		return nil, 0, "", err
	}
	if job.Status != domain.BackupStatusSuccess {
		return nil, 0, "", apperrors.NewBadRequest("Arsip backup ini belum berhasil atau sudah dihapus")
	}
	rc, size, err := uc.store.DownloadStream(ctx, job.ObjectKey)
	if err != nil {
		return nil, 0, "", apperrors.NewInternal(err, "Gagal mengunduh file backup dari R2")
	}
	return rc, size, job.FileName, nil
}

func (uc *backupUseCase) DeleteBackup(ctx context.Context, companyID, jobID uuid.UUID) error {
	job, err := uc.getAuthorizedJob(ctx, companyID, jobID)
	if err != nil {
		return err
	}
	if job.Status == domain.BackupStatusRunning {
		return apperrors.NewBadRequest("Tidak dapat menghapus backup yang masih berjalan")
	}
	if job.ObjectKey != "" && job.Status == domain.BackupStatusSuccess && uc.store != nil && uc.store.Enabled() {
		if err := uc.store.Delete(ctx, job.ObjectKey); err != nil {
			return apperrors.NewInternal(err, "Gagal menghapus file backup dari R2")
		}
	}
	job.Status = domain.BackupStatusPruned
	if err := uc.repo.UpdateJob(ctx, job); err != nil {
		return apperrors.NewInternal(err, "Gagal memperbarui status arsip backup")
	}
	return nil
}

func (uc *backupUseCase) PruneAllScopes(ctx context.Context, companyID uuid.UUID) (*PruneResultDTO, error) {
	setting, err := uc.effectiveSetting(ctx, companyID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat pengaturan retensi")
	}
	tenantPruned, err := uc.pruneScope(ctx, &companyID, domain.BackupScopeTenant, setting.RetentionDays)
	if err != nil {
		return nil, err
	}
	cpPruned := 0
	if setting.IncludeControlPlane {
		cpPruned, err = uc.pruneScope(ctx, nil, domain.BackupScopeControlPlane, setting.RetentionDays)
		if err != nil {
			return nil, err
		}
	}
	return &PruneResultDTO{PrunedCount: tenantPruned + cpPruned}, nil
}

func (uc *backupUseCase) pruneScope(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope, retentionDays int) (int, error) {
	if retentionDays < 1 {
		retentionDays = 90
	}
	jobs, err := uc.repo.ListSuccessJobsDesc(ctx, companyID, scope)
	if err != nil {
		return 0, err
	}
	if len(jobs) <= minSafetyFloorSuccessJobs {
		return 0, nil
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	pruned := 0
	for idx := minSafetyFloorSuccessJobs; idx < len(jobs); idx++ {
		job := jobs[idx]
		if job.StartedAt.After(cutoff) {
			continue
		}
		if uc.store != nil && uc.store.Enabled() && job.ObjectKey != "" {
			if err := uc.store.Delete(ctx, job.ObjectKey); err != nil {
				slog.Warn("failed to delete expired backup from R2", "objectKey", job.ObjectKey, "error", err)
				continue
			}
		}
		job.Status = domain.BackupStatusPruned
		if err := uc.repo.UpdateJob(ctx, &job); err != nil {
			slog.Warn("failed to mark backup as pruned", "jobId", job.ID, "error", err)
			continue
		}
		pruned++
	}
	return pruned, nil
}

func (uc *backupUseCase) RunScheduledTick(ctx context.Context, now time.Time) {
	if uc.store == nil || !uc.store.Enabled() {
		return
	}
	if _, err := uc.dumper.CheckAvailable(); err != nil {
		return
	}
	readyTenants, err := uc.tenantRepo.ListReady(ctx)
	if err != nil {
		slog.Warn("scheduled backup: failed to list ready tenants", "error", err)
		return
	}

	anyControlPlaneNeeded := false
	controlPlaneRetention := uc.backupCfg.RetentionDays
	if controlPlaneRetention < 7 {
		controlPlaneRetention = 90
	}
	controlPlaneSchedule := uc.backupCfg.ScheduleTime
	controlPlaneTZ := uc.backupCfg.Timezone

	for _, td := range readyTenants {
		setting, err := uc.effectiveSetting(ctx, td.CompanyID)
		if err != nil || !setting.Enabled {
			continue
		}
		if setting.IncludeControlPlane {
			anyControlPlaneNeeded = true
			if setting.RetentionDays > controlPlaneRetention {
				controlPlaneRetention = setting.RetentionDays
			}
			controlPlaneSchedule = setting.ScheduleTime
			controlPlaneTZ = setting.Timezone
		}

		due, dayStartUTC := isScheduleDueToday(setting.ScheduleTime, setting.Timezone, now)
		if !due {
			continue
		}
		ran, err := uc.repo.HasScheduledRunSince(ctx, &td.CompanyID, domain.BackupScopeTenant, dayStartUTC)
		if err != nil || ran {
			continue
		}

		if _, err := uc.RunBackupSync(ctx, &td.CompanyID, domain.BackupScopeTenant, td.DatabaseName, domain.BackupTriggerScheduled, nil, "Scheduler Otomatis"); err != nil {
			slog.Warn("scheduled tenant backup failed", "companyId", td.CompanyID, "database", td.DatabaseName, "error", err)
		}
		if _, err := uc.pruneScope(ctx, &td.CompanyID, domain.BackupScopeTenant, setting.RetentionDays); err != nil {
			slog.Warn("scheduled tenant backup prune failed", "companyId", td.CompanyID, "error", err)
		}
	}

	if anyControlPlaneNeeded && strings.TrimSpace(uc.dbCfg.DBName) != "" {
		due, dayStartUTC := isScheduleDueToday(controlPlaneSchedule, controlPlaneTZ, now)
		if due {
			ran, err := uc.repo.HasScheduledRunSince(ctx, nil, domain.BackupScopeControlPlane, dayStartUTC)
			if err == nil && !ran {
				if _, err := uc.RunBackupSync(ctx, nil, domain.BackupScopeControlPlane, uc.dbCfg.DBName, domain.BackupTriggerScheduled, nil, "Scheduler Otomatis"); err != nil {
					slog.Warn("scheduled control-plane backup failed", "database", uc.dbCfg.DBName, "error", err)
				}
				if _, err := uc.pruneScope(ctx, nil, domain.BackupScopeControlPlane, controlPlaneRetention); err != nil {
					slog.Warn("scheduled control-plane backup prune failed", "error", err)
				}
			}
		}
	}
}

func (uc *backupUseCase) getAuthorizedJob(ctx context.Context, companyID, jobID uuid.UUID) (*domain.BackupJob, error) {
	job, err := uc.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencari arsip backup")
	}
	if job == nil {
		return nil, apperrors.NewNotFound("Arsip backup tidak ditemukan")
	}
	if job.Scope != domain.BackupScopeControlPlane && (job.CompanyID == nil || *job.CompanyID != companyID) {
		return nil, apperrors.NewForbidden("Anda tidak berhak mengakses arsip backup perusahaan lain")
	}
	return job, nil
}

func (uc *backupUseCase) tryAcquireLock(dbName string) bool {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	if uc.running[dbName] {
		return false
	}
	uc.running[dbName] = true
	return true
}

func (uc *backupUseCase) releaseLock(dbName string) {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	delete(uc.running, dbName)
}

func (uc *backupUseCase) tryAcquireHeavyOp() bool {
	select {
	case uc.heavyOpSem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (uc *backupUseCase) acquireHeavyOp(ctx context.Context) bool {
	select {
	case uc.heavyOpSem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (uc *backupUseCase) releaseHeavyOp() {
	select {
	case <-uc.heavyOpSem:
	default:
	}
}

func (uc *backupUseCase) storageProvider() string {
	if uc.store == nil {
		return "none"
	}
	return uc.store.ProviderName()
}

func (uc *backupUseCase) storageBucket() string {
	if uc.store == nil {
		return ""
	}
	return uc.store.BucketName()
}

func sanitizeToken(raw string) string {
	cleaned := sanitizeCodeRe.ReplaceAllString(strings.TrimSpace(raw), "_")
	cleaned = strings.Trim(cleaned, "_")
	if cleaned == "" {
		return "db"
	}
	return strings.ToLower(cleaned)
}

func parseHourMinute(hhmm string) (int, int, bool) {
	m := scheduleTimeRe.FindStringSubmatch(strings.TrimSpace(hhmm))
	if len(m) != 3 {
		return 0, 0, false
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return h, min, true
}

func loadLoc(tz string) *time.Location {
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation("Asia/Jakarta")
	}
	if loc == nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func computeNextRun(scheduleTime, tz string, now time.Time) time.Time {
	h, m, ok := parseHourMinute(scheduleTime)
	if !ok {
		return time.Time{}
	}
	loc := loadLoc(tz)
	local := now.In(loc)
	candidate := time.Date(local.Year(), local.Month(), local.Day(), h, m, 0, 0, loc)
	if !local.Before(candidate) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate
}

func isScheduleDueToday(scheduleTime, tz string, now time.Time) (due bool, dayStartUTC time.Time) {
	h, m, ok := parseHourMinute(scheduleTime)
	if !ok {
		return false, time.Time{}
	}
	loc := loadLoc(tz)
	local := now.In(loc)
	target := time.Date(local.Year(), local.Month(), local.Day(), h, m, 0, 0, loc)
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return !local.Before(target), dayStart.UTC()
}
