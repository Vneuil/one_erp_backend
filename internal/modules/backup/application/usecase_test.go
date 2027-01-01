package application

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	"github.com/google/uuid"
)

type memBackupRepo struct {
	jobs        map[uuid.UUID]domain.BackupJob
	restoreJobs map[uuid.UUID]domain.RestoreJob
	settings    map[uuid.UUID]domain.BackupSetting
}

func newMemBackupRepo() *memBackupRepo {
	return &memBackupRepo{
		jobs:        make(map[uuid.UUID]domain.BackupJob),
		restoreJobs: make(map[uuid.UUID]domain.RestoreJob),
		settings:    make(map[uuid.UUID]domain.BackupSetting),
	}
}

func (m *memBackupRepo) CreateJob(_ context.Context, job *domain.BackupJob) error {
	m.jobs[job.ID] = *job
	return nil
}

func (m *memBackupRepo) UpdateJob(_ context.Context, job *domain.BackupJob) error {
	m.jobs[job.ID] = *job
	return nil
}

func (m *memBackupRepo) GetJobByID(_ context.Context, id uuid.UUID) (*domain.BackupJob, error) {
	j, ok := m.jobs[id]
	if !ok {
		return nil, nil
	}
	copyJ := j
	return &copyJ, nil
}

func (m *memBackupRepo) ListJobs(_ context.Context, filter domain.JobListFilter) ([]domain.BackupJob, int64, error) {
	var res []domain.BackupJob
	for _, j := range m.jobs {
		if j.CompanyID != nil && *j.CompanyID == filter.CompanyID {
			res = append(res, j)
		} else if filter.IncludeControlPlane && j.Scope == domain.BackupScopeControlPlane {
			res = append(res, j)
		}
	}
	sort.Slice(res, func(i, k int) bool {
		return res[i].StartedAt.After(res[k].StartedAt)
	})
	return res, int64(len(res)), nil
}

func (m *memBackupRepo) matchScopeCompany(j domain.BackupJob, companyID *uuid.UUID, scope domain.BackupScope) bool {
	if j.Scope != scope {
		return false
	}
	if companyID == nil {
		return j.CompanyID == nil
	}
	return j.CompanyID != nil && *j.CompanyID == *companyID
}

func (m *memBackupRepo) GetLastSuccessJob(ctx context.Context, companyID *uuid.UUID, scope domain.BackupScope) (*domain.BackupJob, error) {
	list, err := m.ListSuccessJobsDesc(ctx, companyID, scope)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (m *memBackupRepo) GetAggregateStats(_ context.Context, companyID uuid.UUID) (int64, int64, error) {
	var count, bytes int64
	for _, j := range m.jobs {
		if j.Status == domain.BackupStatusSuccess && ((j.CompanyID != nil && *j.CompanyID == companyID) || j.Scope == domain.BackupScopeControlPlane) {
			count++
			bytes += j.SizeBytes
		}
	}
	return count, bytes, nil
}

func (m *memBackupRepo) HasScheduledRunSince(_ context.Context, companyID *uuid.UUID, scope domain.BackupScope, sinceUTC time.Time) (bool, error) {
	for _, j := range m.jobs {
		if m.matchScopeCompany(j, companyID, scope) &&
			j.TriggerType == domain.BackupTriggerScheduled &&
			(j.Status == domain.BackupStatusSuccess || j.Status == domain.BackupStatusRunning ||
				(j.Status == domain.BackupStatusFailed && j.StartedAt.After(time.Now().Add(-domain.ScheduledRetryDelay)))) &&
			!j.StartedAt.Before(sinceUTC) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memBackupRepo) ListSuccessJobsDesc(_ context.Context, companyID *uuid.UUID, scope domain.BackupScope) ([]domain.BackupJob, error) {
	var res []domain.BackupJob
	for _, j := range m.jobs {
		if j.Status == domain.BackupStatusSuccess && m.matchScopeCompany(j, companyID, scope) {
			res = append(res, j)
		}
	}
	sort.Slice(res, func(i, k int) bool {
		return res[i].StartedAt.After(res[k].StartedAt)
	})
	return res, nil
}

func (m *memBackupRepo) GetSetting(_ context.Context, companyID uuid.UUID) (*domain.BackupSetting, error) {
	s, ok := m.settings[companyID]
	if !ok {
		return nil, nil
	}
	copyS := s
	return &copyS, nil
}

func (m *memBackupRepo) SaveSetting(_ context.Context, setting *domain.BackupSetting) error {
	m.settings[setting.CompanyID] = *setting
	return nil
}

func (m *memBackupRepo) CreateRestoreJob(_ context.Context, job *domain.RestoreJob) error {
	m.restoreJobs[job.ID] = *job
	return nil
}

func (m *memBackupRepo) UpdateRestoreJob(_ context.Context, job *domain.RestoreJob) error {
	m.restoreJobs[job.ID] = *job
	return nil
}

func (m *memBackupRepo) GetRestoreJobByID(_ context.Context, id uuid.UUID) (*domain.RestoreJob, error) {
	j, ok := m.restoreJobs[id]
	if !ok {
		return nil, nil
	}
	copyJ := j
	return &copyJ, nil
}

func (m *memBackupRepo) ListRestoreJobs(_ context.Context, companyID uuid.UUID, _, _ int) ([]domain.RestoreJob, int64, error) {
	var res []domain.RestoreJob
	for _, j := range m.restoreJobs {
		if j.CompanyID == companyID {
			res = append(res, j)
		}
	}
	sort.Slice(res, func(i, k int) bool {
		return res[i].StartedAt.After(res[k].StartedAt)
	})
	return res, int64(len(res)), nil
}

type fakeDumper struct {
	sqlContent string
}

func (f *fakeDumper) CheckAvailable() (string, error) {
	return "pg_dump (PostgreSQL) 16.4", nil
}

func (f *fakeDumper) DumpGzipToFile(_ context.Context, _ config.DatabaseConfig, _ string) (string, int64, string, error) {
	tmp, err := os.CreateTemp("", "test-dump-*.sql.gz")
	if err != nil {
		return "", 0, "", err
	}
	defer tmp.Close()

	h := sha256.New()
	mw := io.MultiWriter(tmp, h)
	gz := gzip.NewWriter(mw)
	if _, err := gz.Write([]byte(f.sqlContent)); err != nil {
		return "", 0, "", err
	}
	if err := gz.Close(); err != nil {
		return "", 0, "", err
	}
	st, err := tmp.Stat()
	if err != nil {
		return "", 0, "", err
	}
	return tmp.Name(), st.Size(), hex.EncodeToString(h.Sum(nil)), nil
}

type fakeRestorer struct {
	called   bool
	dbName   string
	gotSQL   string
	forceErr error
}

func (f *fakeRestorer) CheckAvailable() (string, error) {
	return "psql (PostgreSQL) 16.4", nil
}

func (f *fakeRestorer) RestoreFromFile(_ context.Context, _ config.DatabaseConfig, dbName, filePath string, isGzip bool) error {
	f.called = true
	f.dbName = dbName
	if f.forceErr != nil {
		return f.forceErr
	}
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	var r io.Reader = file
	if isGzip {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return err
		}
		defer gz.Close()
		r = gz
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.gotSQL = string(raw)
	return nil
}

type fakeLifecycle struct {
	events    []string
	restoring map[uuid.UUID]bool
}

func newFakeLifecycle() *fakeLifecycle {
	return &fakeLifecycle{restoring: make(map[uuid.UUID]bool)}
}

func (l *fakeLifecycle) SetRestoring(companyID uuid.UUID, active bool) {
	if active {
		l.restoring[companyID] = true
		l.events = append(l.events, "set_restoring_true")
	} else {
		delete(l.restoring, companyID)
		l.events = append(l.events, "set_restoring_false")
	}
}

func (l *fakeLifecycle) IsRestoring(companyID uuid.UUID) bool {
	return l.restoring[companyID]
}

func (l *fakeLifecycle) Evict(_ uuid.UUID) {
	l.events = append(l.events, "evict")
}

func (l *fakeLifecycle) TerminateConnections(_ context.Context, _ string) error {
	l.events = append(l.events, "terminate")
	return nil
}

type fakeTenantRepo struct {
	tenants []tenantDomain.TenantDatabase
}

func (f *fakeTenantRepo) Create(_ context.Context, _ *tenantDomain.TenantDatabase) error { return nil }
func (f *fakeTenantRepo) Update(_ context.Context, _ *tenantDomain.TenantDatabase) error { return nil }
func (f *fakeTenantRepo) GetByCompanyID(_ context.Context, companyID uuid.UUID) (*tenantDomain.TenantDatabase, error) {
	for _, td := range f.tenants {
		if td.CompanyID == companyID {
			copyTD := td
			return &copyTD, nil
		}
	}
	return nil, nil
}
func (f *fakeTenantRepo) ListReady(_ context.Context) ([]tenantDomain.TenantDatabase, error) {
	return f.tenants, nil
}

func TestRunBackupSyncAndDownloadRoundTrip(t *testing.T) {
	ctx := context.Background()
	repo := newMemBackupRepo()
	store := storage.NewLocalStream(t.TempDir())
	compID := uuid.New()
	userID := uuid.New()

	dumper := &fakeDumper{sqlContent: "CREATE TABLE invoices (id uuid);\n"}
	restorer := &fakeRestorer{}
	lc := newFakeLifecycle()
	tenantRepo := &fakeTenantRepo{
		tenants: []tenantDomain.TenantDatabase{{CompanyID: compID, DatabaseName: "one_erp_manna", Status: tenantDomain.TenantDBStatusReady}},
	}
	backupCfg := config.BackupConfig{
		Enabled:       true,
		R2Prefix:      "backups",
		ScheduleTime:  "02:00",
		Timezone:      "Asia/Jakarta",
		RetentionDays: 90,
	}

	uc := NewBackupUseCase(repo, store, dumper, restorer, lc, config.DatabaseConfig{DBName: "one_erp"}, backupCfg, tenantRepo, func(_ context.Context, _ uuid.UUID) (string, string) {
		return "MANNA", "CV Manna"
	})

	job, err := uc.RunBackupSync(ctx, &compID, domain.BackupScopeTenant, "one_erp_manna", domain.BackupTriggerManual, &userID, "Koh Steven")
	if err != nil {
		t.Fatalf("RunBackupSync failed: %v", err)
	}
	if job.Status != domain.BackupStatusSuccess {
		t.Fatalf("expected status success, got %s (%s)", job.Status, job.ErrorMessage)
	}
	if !strings.HasPrefix(job.ObjectKey, "backups/tenants/manna_"+compID.String()) || !strings.HasSuffix(job.FileName, ".sql.gz") {
		t.Fatalf("unexpected object key %q or file name %q", job.ObjectKey, job.FileName)
	}
	if len(job.SHA256) != 64 || job.SizeBytes == 0 {
		t.Fatalf("expected valid sha256 and size, got sha=%q size=%d", job.SHA256, job.SizeBytes)
	}

	rc, size, fileName, err := uc.DownloadBackup(ctx, compID, job.ID)
	if err != nil {
		t.Fatalf("DownloadBackup failed: %v", err)
	}
	defer rc.Close()
	if fileName != job.FileName || size != job.SizeBytes {
		t.Fatalf("download mismatch file=%q size=%d", fileName, size)
	}

	gzr, err := gzip.NewReader(rc)
	if err != nil {
		t.Fatalf("expected valid gzip archive: %v", err)
	}
	defer gzr.Close()
	raw, err := io.ReadAll(gzr)
	if err != nil || string(raw) != dumper.sqlContent {
		t.Fatalf("unexpected gunzip content: %q %v", raw, err)
	}
}

func TestPruneEnforcesMinimumSafetyFloorOfThree(t *testing.T) {
	ctx := context.Background()
	repo := newMemBackupRepo()
	store := storage.NewLocalStream(t.TempDir())
	compID := uuid.New()

	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		key := "backups/tenants/manna/old_" + string(rune('a'+i)) + ".sql.gz"
		_, _ = store.Upload(ctx, key, []byte("sql"), "application/gzip")
		id := uuid.New()
		_ = repo.CreateJob(ctx, &domain.BackupJob{
			CompanyID: &compID,
			Scope:     domain.BackupScopeTenant,
			Status:    domain.BackupStatusSuccess,
			ObjectKey: key,
			FileName:  "old.sql.gz",
			SizeBytes: 3,
			StartedAt: now.AddDate(0, 0, -(100 + i)),
		})
		if j, ok := repo.jobs[uuid.Nil]; ok {
			j.ID = id
			repo.jobs[id] = j
			delete(repo.jobs, uuid.Nil)
		}
	}

	uc := NewBackupUseCase(repo, store, &fakeDumper{}, &fakeRestorer{}, newFakeLifecycle(), config.DatabaseConfig{}, config.BackupConfig{RetentionDays: 90, Timezone: "Asia/Jakarta"}, &fakeTenantRepo{}, nil)
	res, err := uc.PruneAllScopes(ctx, compID)
	if err != nil {
		t.Fatalf("PruneAllScopes failed: %v", err)
	}
	if res.PrunedCount != 2 {
		t.Fatalf("expected 2 backups pruned (preserving 3 safety floor), got %d", res.PrunedCount)
	}

	remaining, err := repo.ListSuccessJobsDesc(ctx, &compID, domain.BackupScopeTenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 3 {
		t.Fatalf("expected 3 remaining backups, got %d", len(remaining))
	}
}

func TestRestoreFromR2PipelineSuccess(t *testing.T) {
	ctx := context.Background()
	repo := newMemBackupRepo()
	store := storage.NewLocalStream(t.TempDir())
	compID := uuid.New()
	userID := uuid.New()

	dumper := &fakeDumper{sqlContent: "CREATE TABLE orders (id int);\n"}
	restorer := &fakeRestorer{}
	lc := newFakeLifecycle()
	tenantRepo := &fakeTenantRepo{
		tenants: []tenantDomain.TenantDatabase{{CompanyID: compID, DatabaseName: "one_erp_manna", Status: tenantDomain.TenantDBStatusReady}},
	}
	uc := NewBackupUseCase(repo, store, dumper, restorer, lc, config.DatabaseConfig{DBName: "one_erp"}, config.BackupConfig{R2Prefix: "backups", RetentionDays: 90}, tenantRepo, nil)

	srcJob, err := uc.RunBackupSync(ctx, &compID, domain.BackupScopeTenant, "one_erp_manna", domain.BackupTriggerManual, &userID, "Owner")
	if err != nil {
		t.Fatal(err)
	}

	rJob, err := uc.TriggerRestoreFromR2(ctx, compID, RestoreFromR2DTO{
		BackupJobID: srcJob.ID.String(),
		ConfirmText: "RESTORE",
	}, userID, "Owner")
	if err != nil {
		t.Fatalf("TriggerRestoreFromR2 failed: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var latest *domain.RestoreJob
	for time.Now().Before(deadline) {
		latest, _ = repo.GetRestoreJobByID(ctx, rJob.ID)
		if latest != nil && latest.Status != domain.BackupStatusRunning {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if latest == nil || latest.Status != domain.BackupStatusSuccess {
		t.Fatalf("expected restore success, got %+v", latest)
	}
	if latest.PreRestoreBackupJobID == nil {
		t.Fatal("expected PreRestoreBackupJobID to be recorded")
	}
	preJob, _ := repo.GetJobByID(ctx, *latest.PreRestoreBackupJobID)
	if preJob == nil || preJob.TriggerType != domain.BackupTriggerPreRestore || preJob.Status != domain.BackupStatusSuccess {
		t.Fatalf("expected pre_restore safety backup success, got %+v", preJob)
	}
	if !restorer.called || restorer.gotSQL != dumper.sqlContent {
		t.Fatalf("unexpected restored SQL: called=%v sql=%q", restorer.called, restorer.gotSQL)
	}
	wantEvents := []string{"set_restoring_true", "evict", "terminate", "set_restoring_false"}
	if strings.Join(lc.events, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("lifecycle sequence = %v, want %v", lc.events, wantEvents)
	}
}

func TestRestoreFromR2RejectsChecksumMismatchAndControlPlane(t *testing.T) {
	ctx := context.Background()
	repo := newMemBackupRepo()
	store := storage.NewLocalStream(t.TempDir())
	compID := uuid.New()
	userID := uuid.New()

	dumper := &fakeDumper{sqlContent: "SELECT 1;\n"}
	restorer := &fakeRestorer{}
	lc := newFakeLifecycle()
	tenantRepo := &fakeTenantRepo{
		tenants: []tenantDomain.TenantDatabase{{CompanyID: compID, DatabaseName: "one_erp_manna", Status: tenantDomain.TenantDBStatusReady}},
	}
	uc := NewBackupUseCase(repo, store, dumper, restorer, lc, config.DatabaseConfig{DBName: "one_erp"}, config.BackupConfig{R2Prefix: "backups"}, tenantRepo, nil)

	// 1. Control-plane restore must be refused via API
	cpJob, err := uc.RunBackupSync(ctx, nil, domain.BackupScopeControlPlane, "one_erp", domain.BackupTriggerManual, &userID, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.TriggerRestoreFromR2(ctx, compID, RestoreFromR2DTO{
		BackupJobID: cpJob.ID.String(),
		ConfirmText: "RESTORE",
	}, userID, "Owner"); err == nil {
		t.Fatal("expected control_plane restore to be rejected")
	}

	// 2. Checksum mismatch must fail before touching DB or calling restorer
	srcJob, err := uc.RunBackupSync(ctx, &compID, domain.BackupScopeTenant, "one_erp_manna", domain.BackupTriggerManual, &userID, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	srcJob.SHA256 = strings.Repeat("0", 64)
	_ = repo.UpdateJob(ctx, srcJob)

	rJob, err := uc.TriggerRestoreFromR2(ctx, compID, RestoreFromR2DTO{
		BackupJobID: srcJob.ID.String(),
		ConfirmText: "RESTORE",
	}, userID, "Owner")
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var latest *domain.RestoreJob
	for time.Now().Before(deadline) {
		latest, _ = repo.GetRestoreJobByID(ctx, rJob.ID)
		if latest != nil && latest.Status != domain.BackupStatusRunning {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if latest == nil || latest.Status != domain.BackupStatusFailed {
		t.Fatalf("expected checksum mismatch to fail restore job, got %+v", latest)
	}
	if restorer.called {
		t.Fatal("restorer must NOT be called when SHA-256 verification fails")
	}
	if len(lc.events) != 0 {
		t.Fatalf("lifecycle must NOT be triggered on checksum failure, got %v", lc.events)
	}
}
