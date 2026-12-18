package backup

import (
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/backup/application"
	backupHTTP "github.com/divinecoid/one-backend/internal/modules/backup/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/backup/domain"
	"github.com/divinecoid/one-backend/internal/modules/backup/infrastructure"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	UseCase   application.BackupUseCase
	Scheduler *application.BackupScheduler
}

func NewModule(
	controlDB *gorm.DB,
	router fiber.Router,
	jwtSecret string,
	dbCfg config.DatabaseConfig,
	backupCfg config.BackupConfig,
	store storage.StreamStorage,
	tenantRepo tenantDomain.TenantDatabaseRepository,
	lifecycle domain.TenantLifecycleController,
	companyLookup application.CompanyLookupFunc,
	resolveRoles backupHTTP.ResolveUserRolesFunc,
) *Module {
	if err := infrastructure.AutoMigrate(controlDB); err != nil {
		slog.Warn("failed to auto-migrate backup schema", "error", err)
	}

	repo := infrastructure.NewBackupRepository(controlDB)
	dumper := infrastructure.NewPGDumper(backupCfg.PGDumpPath)
	restorer := infrastructure.NewPGRestorer(backupCfg.PSQLPath)
	uc := application.NewBackupUseCase(repo, store, dumper, restorer, lifecycle, dbCfg, backupCfg, tenantRepo, companyLookup)

	handler := backupHTTP.NewHandler(uc, backupCfg.MaxRestoreMB)
	handler.RegisterRoutes(router, jwtSecret, resolveRoles)

	var sched *application.BackupScheduler
	if backupCfg.Enabled {
		sched = application.NewBackupScheduler(uc)
		sched.Start()
	}

	slog.Info("backup module initialized", "provider", store.ProviderName(), "bucket", store.BucketName())
	return &Module{
		UseCase:   uc,
		Scheduler: sched,
	}
}

func (m *Module) Stop() {
	if m != nil && m.Scheduler != nil {
		m.Scheduler.Stop()
	}
}
