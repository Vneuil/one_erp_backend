package hrm

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	"github.com/divinecoid/one-backend/internal/modules/hrm/application"
	"github.com/divinecoid/one-backend/internal/modules/hrm/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/modules/hrm/infrastructure"
	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, opts ...any) *Module {
	var cpDB *gorm.DB
	var store storage.Storage
	for _, o := range opts {
		switch v := o.(type) {
		case *gorm.DB:
			cpDB = v
		case storage.Storage:
			store = v
		}
	}

	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "hrm",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(
				&domain.Employee{},
				&domain.Attendance{},
				&domain.AttendanceLocation{},
				&domain.EmployeeCertificate{},
				&domain.JobdescAcknowledgment{},
				&domain.KPIParameter{},
				&domain.KPIEvaluation{},
				&domain.KPIEvaluationItem{},
				&domain.TrainingSchedule{},
				&domain.TrainingParticipant{},
				&domain.TrainingEvaluation{},
				&domain.EmployeeRequisition{},
			)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewHRMRepository(tenantDB)
			hrisRepo := infrastructure.NewHRISRepository(tenantDB)
			uc := application.NewHRMUseCase(repo)
			if err := uc.SeedInitialData(context.Background()); err != nil {
				return err
			}
			svc := application.NewHRISService(repo, hrisRepo, store, nil)
			return svc.SeedKPIParameters(context.Background())
		},
	})

	// Give every company member an employee record the first time they use the
	// company, so leave, attendance and reimbursements work without manual setup.
	tenantMgr.RegisterUserOnboarding(func(ctx context.Context, tenantDB *gorm.DB, u tenantMgr.OnboardingUser) error {
		_, err := application.EnsureEmployeeForMember(ctx, infrastructure.NewHRMRepository(tenantDB), application.MemberIdentity{
			Name: u.Name, Email: u.Email, Role: u.Role, TenantID: u.TenantID,
		})
		return err
	})

	handler := http.NewHandlerWithDeps(cpDB, store)
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("HRM module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}

// JobdescAckGate enforces the First-Login Jobdesc Audit Gate for EMPLOYEE users.
func JobdescAckGate(manager *tenantMgr.Manager) fiber.Handler {
	return http.JobdescAckGate(manager)
}

// NewUserEmployeeSyncer creates the 1:1 reverse-sync hook for modules/user.
func NewUserEmployeeSyncer(cpDB *gorm.DB, manager *tenantMgr.Manager) userApp.EmployeeSyncer {
	return application.NewUserEmployeeSyncer(cpDB, manager)
}
