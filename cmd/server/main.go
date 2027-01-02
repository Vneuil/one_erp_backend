package main

import (
	"context"
	"github.com/google/uuid"
	"log"
	"log/slog"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/ai"
	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/foundation/database"
	"github.com/divinecoid/one-backend/internal/foundation/http"
	"github.com/divinecoid/one-backend/internal/foundation/license"
	"github.com/divinecoid/one-backend/internal/foundation/logger"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/notify"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/activitylog"
	"github.com/divinecoid/one-backend/internal/modules/aiassistant"
	"github.com/divinecoid/one-backend/internal/modules/approval"
	"github.com/divinecoid/one-backend/internal/modules/assets"
	"github.com/divinecoid/one-backend/internal/modules/auth"
	"github.com/divinecoid/one-backend/internal/modules/backup"
	backupDomain "github.com/divinecoid/one-backend/internal/modules/backup/domain"
	"github.com/divinecoid/one-backend/internal/modules/banking"
	"github.com/divinecoid/one-backend/internal/modules/checkout"
	"github.com/divinecoid/one-backend/internal/modules/collaboration"
	"github.com/divinecoid/one-backend/internal/modules/commission"
	"github.com/divinecoid/one-backend/internal/modules/company"
	companyDomain "github.com/divinecoid/one-backend/internal/modules/company/domain"
	"github.com/divinecoid/one-backend/internal/modules/contracts"
	"github.com/divinecoid/one-backend/internal/modules/cooperative"
	"github.com/divinecoid/one-backend/internal/modules/crm"
	"github.com/divinecoid/one-backend/internal/modules/crmplus"
	"github.com/divinecoid/one-backend/internal/modules/currency"
	"github.com/divinecoid/one-backend/internal/modules/customer"
	"github.com/divinecoid/one-backend/internal/modules/device"
	"github.com/divinecoid/one-backend/internal/modules/docflow"
	"github.com/divinecoid/one-backend/internal/modules/finance"
	"github.com/divinecoid/one-backend/internal/modules/fingerprint"
	"github.com/divinecoid/one-backend/internal/modules/goal"
	"github.com/divinecoid/one-backend/internal/modules/guestbook"
	"github.com/divinecoid/one-backend/internal/modules/guesthygiene"
	"github.com/divinecoid/one-backend/internal/modules/hrletters"
	"github.com/divinecoid/one-backend/internal/modules/hrm"
	"github.com/divinecoid/one-backend/internal/modules/hrops"
	"github.com/divinecoid/one-backend/internal/modules/integration"
	"github.com/divinecoid/one-backend/internal/modules/inventory"
	"github.com/divinecoid/one-backend/internal/modules/kpi"
	"github.com/divinecoid/one-backend/internal/modules/leave"
	"github.com/divinecoid/one-backend/internal/modules/lms"
	"github.com/divinecoid/one-backend/internal/modules/loyalty"
	"github.com/divinecoid/one-backend/internal/modules/maintenance"
	"github.com/divinecoid/one-backend/internal/modules/manufacturing"
	"github.com/divinecoid/one-backend/internal/modules/marketplace"
	"github.com/divinecoid/one-backend/internal/modules/omnichannel"
	omnichannelHttp "github.com/divinecoid/one-backend/internal/modules/omnichannel/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/payroll"
	"github.com/divinecoid/one-backend/internal/modules/platform"
	"github.com/divinecoid/one-backend/internal/modules/pos"
	"github.com/divinecoid/one-backend/internal/modules/pricing"
	"github.com/divinecoid/one-backend/internal/modules/procurement"
	"github.com/divinecoid/one-backend/internal/modules/product"
	"github.com/divinecoid/one-backend/internal/modules/project"
	"github.com/divinecoid/one-backend/internal/modules/projectcost"
	"github.com/divinecoid/one-backend/internal/modules/projecttask"
	"github.com/divinecoid/one-backend/internal/modules/projectticket"
	"github.com/divinecoid/one-backend/internal/modules/provisioning"
	"github.com/divinecoid/one-backend/internal/modules/qc"
	"github.com/divinecoid/one-backend/internal/modules/rbac"
	"github.com/divinecoid/one-backend/internal/modules/recruitment"
	"github.com/divinecoid/one-backend/internal/modules/reimbursement"
	"github.com/divinecoid/one-backend/internal/modules/report"
	"github.com/divinecoid/one-backend/internal/modules/sales"
	"github.com/divinecoid/one-backend/internal/modules/salesman"
	"github.com/divinecoid/one-backend/internal/modules/shipping"
	"github.com/divinecoid/one-backend/internal/modules/supplier"
	"github.com/divinecoid/one-backend/internal/modules/support"
	"github.com/divinecoid/one-backend/internal/modules/systemlogs"
	"github.com/divinecoid/one-backend/internal/modules/tax"
	taxDomain "github.com/divinecoid/one-backend/internal/modules/tax/domain"
	taxInfra "github.com/divinecoid/one-backend/internal/modules/tax/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/tenant"
	tenantInfra "github.com/divinecoid/one-backend/internal/modules/tenant/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/todo"
	"github.com/divinecoid/one-backend/internal/modules/user"
	"github.com/divinecoid/one-backend/internal/modules/warehouse"
	"github.com/divinecoid/one-backend/internal/modules/workspace"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"gorm.io/gorm"
)

type tenantRestoreLifecycle struct {
	manager   *tenantMgr.Manager
	controlDB *gorm.DB
}

func (l *tenantRestoreLifecycle) SetRestoring(companyID uuid.UUID, active bool) {
	l.manager.SetRestoring(companyID, active)
}

func (l *tenantRestoreLifecycle) IsRestoring(companyID uuid.UUID) bool {
	return l.manager.IsRestoring(companyID)
}

func (l *tenantRestoreLifecycle) Evict(companyID uuid.UUID) {
	l.manager.Evict(companyID)
}

func (l *tenantRestoreLifecycle) TerminateConnections(ctx context.Context, dbName string) error {
	return l.controlDB.WithContext(ctx).Exec(
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = ? AND pid <> pg_backend_pid()",
		dbName,
	).Error
}

var _ backupDomain.TenantLifecycleController = (*tenantRestoreLifecycle)(nil)

func main() {
	// 1. Load Configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	tenantMgr.SetDemoSeeding(cfg.App.SeedDemoData)

	// 2. Initialize Structured Logger
	logger.Init(cfg.App.Env)
	slog.Info("initializing application", "name", cfg.App.Name, "env", cfg.App.Env)

	// 3. Connect to PostgreSQL
	db, err := database.Connect(&cfg.Database, cfg.App.IsDevelopment())
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		log.Fatalf("database connection error: %v", err)
	}
	defer func() {
		if err := database.Close(db); err != nil {
			slog.Error("failed to close database connection", "error", err)
		}
	}()

	// 4. Create HTTP Server
	server := http.NewServer(cfg, db)

	if err := db.Use(audit.NewGORMPlugin()); err != nil {
		slog.Warn("failed to register audit GORM plugin on control-plane db", "error", err)
	}

	// Tenant registry (control-plane) + per-tenant connection pool manager. Created
	// before the middleware below because member onboarding needs it.
	tenantRegistryRepo := tenantInfra.NewTenantDatabaseRepository(db)
	tenantManager := tenantMgr.NewManager(&cfg.Database, tenantRegistryRepo)
	tenantManager.RegisterDBHook(func(tdb *gorm.DB) {
		if err := tdb.Use(audit.NewGORMPlugin()); err != nil {
			slog.Warn("failed to register audit GORM plugin on tenant db", "error", err)
		}
	})

	// Auto-migrate platform subscriptions schema for license & billing
	if err := license.AutoMigrate(db); err != nil {
		slog.Warn("failed to auto-migrate platform_subscriptions schema", "error", err)
	}

	// License enforcement: blocks tenant business-data requests once a
	// company's trial/paid subscription has actually lapsed. Mounted before
	// any module registers routes; exempts /auth, /tenant, /companies and
	// /platform (billing) so an expired customer can still log in and pay.
	server.V1.Use(middleware.RequireActiveLicense(db, cfg.JWT.Secret))
	// Deactivated-user enforcement: blocks API access for a user as soon as
	// an admin deactivates their account, instead of waiting for their
	// existing JWT to expire naturally. See RequireActiveUser's doc comment.
	server.V1.Use(middleware.RequireActiveUser(db, cfg.JWT.Secret))
	workflowStepChecker := rbac.WithWorkflowStepChecker(func(
		ctx context.Context,
		companyID uuid.UUID,
		tenantID *uuid.UUID,
		docType string,
		docID uuid.UUID,
		roleIDs []uuid.UUID,
		roleNames []string,
	) bool {
		tdb, err := tenantManager.GetDB(ctx, companyID)
		if err != nil || tdb == nil {
			return false
		}
		if !tdb.Migrator().HasTable("approval_requests") || !tdb.Migrator().HasTable("approval_steps") {
			return false
		}
		q := tdb.WithContext(ctx).
			Table("approval_steps").
			Joins("JOIN approval_requests ON approval_requests.id = approval_steps.request_id").
			Where(
				"approval_requests.document_type = ? AND approval_requests.document_id = ? AND approval_requests.status = 'pending' AND approval_steps.status = 'pending' AND approval_steps.level_order = approval_requests.current_level",
				docType, docID,
			)
		if tenantID != nil {
			q = q.Where("approval_requests.tenant_id = ?", *tenantID)
		}
		lowerNames := make([]string, 0, len(roleNames))
		seen := make(map[string]bool, len(roleNames))
		for _, rn := range roleNames {
			k := strings.ToLower(strings.TrimSpace(rn))
			if k != "" && !seen[k] {
				seen[k] = true
				lowerNames = append(lowerNames, k)
			}
		}
		switch {
		case len(roleIDs) > 0 && len(lowerNames) > 0:
			q = q.Where("(approval_steps.approver_role_id IN ? OR LOWER(approval_steps.approver_role) IN ?)", roleIDs, lowerNames)
		case len(roleIDs) > 0:
			q = q.Where("approval_steps.approver_role_id IN ?", roleIDs)
		case len(lowerNames) > 0:
			q = q.Where("LOWER(approval_steps.approver_role) IN ?", lowerNames)
		default:
			return false
		}
		var count int64
		if err := q.Count(&count).Error; err != nil {
			return false
		}
		return count > 0
	})
	server.V1.Use(rbac.Enforce(db, workflowStepChecker))
	// Approval-type actions (approve/reject/pay/post) additionally need approval
	// rights: admin, a manager account, a custom role with CanApprove, or being
	// the active approver on the document's dynamic approval workflow.
	server.V1.Use(rbac.ApprovalGate(db, workflowStepChecker))
	// Make the caller's identity available to use cases (self-approval checks).
	server.V1.Use(middleware.ActorContext())
	// First use of a company by a member creates their HR employee record.
	server.V1.Use(middleware.EnsureUserOnboarded(cfg.App.AutoOnboardEmployees, tenantManager, func(id uuid.UUID) string {
		var name string
		db.Table("users").Select("name").Where("id = ?", id).Scan(&name)
		return name
	}, tenantMgr.RunUserOnboarding))
	// First-Login Jobdesc Audit Gate: EMPLOYEE users must acknowledge their Job Description first.
	server.V1.Use(hrm.JobdescAckGate(tenantManager))
	server.V1.Use(activitylog.Logger(db, tenantManager))

	// 5. Initialize Modules (Modular Monolith Dependency Injection)
	objectStore := storage.NewWithLocalFallback(cfg.R2, cfg.Storage.LocalDir)

	companyMod := company.NewModule(db, server.V1, cfg.JWT.Secret, objectStore)
	platform.NewModule(db, server.V1)
	checkout.NewModule(db, server.V1, cfg.Xendit)
	userMod := user.NewModule(db, server.V1, cfg.JWT.Secret)
	userMod.SetStorage(objectStore)
	userMod.SetEmployeeSyncer(hrm.NewUserEmployeeSyncer(db, tenantManager))
	rbacMod := rbac.NewModule(db, server.V1, cfg.JWT.Secret)

	tenantMod := tenant.NewModule(db, server.V1, cfg.JWT.Secret, &cfg.Database, tenantManager)

	notifier := notify.New(cfg.Email, cfg.WhatsApp)

	authMod := auth.NewModule(db, userMod.Repo, companyMod.Repo, tenantMod.MembershipRepo, rbacMod.Repo, notifier, cfg.Frontend.BaseURL, server.V1, cfg.JWT.Secret, cfg.JWT.ExpiresIn)
	authMod.SetStorage(objectStore)
	authMod.SetTenantResolver(func(ctx context.Context, companyID, userID uuid.UUID) *uuid.UUID {
		tenantDB, err := tenantManager.GetDB(ctx, companyID)
		if err != nil || tenantDB == nil {
			return nil
		}
		tenantID, err := workspace.LoginTenant(ctx, tenantDB, userID)
		if err != nil {
			slog.Warn("failed to resolve the sign-in tenant", "companyId", companyID, "error", err)
			return nil
		}
		return tenantID
	})

	// Internal, service-to-service endpoints for the standalone abc-backend
	// (Associate Business Consultant program) to provision real companies
	// and tenant databases here - mounted on the raw app, outside /api/v1,
	// so it never passes through the license/RBAC/activity-log middlewares
	// above, which expect a normal user JWT this caller will never have.
	internalGroup := server.App.Group("/internal")
	provisioning.NewModule(
		internalGroup,
		companyMod.Repo, userMod.Repo, tenantMod.MembershipRepo, tenantMod.UseCase,
		cfg.JWT.Secret, cfg.JWT.ExpiresIn, cfg.Internal.ProvisioningToken,
	)

	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name:     "docseq",
		Migrate:  docseq.AutoMigrate,
		SeedKind: tenantMgr.SeedReference,
	})

	product.NewModule(server.V1, cfg.JWT.Secret, tenantManager, objectStore)
	customer.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	salesman.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	pricing.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	activitylog.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db)
	approval.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	currency.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	aiassistant.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db)
	// Confirmed AI actions run through the real REST API in-process (RBAC, activity log apply).
	aiassistant.SetLoopback(server.App, cfg.JWT.Secret)
	aiassistant.SetPublicURL(cfg.App.PublicAPIURL)
	// The AI shares the platform WhatsApp number. It must fail closed: without the
	// app secret the webhook signature is not verified and messages could be forged.
	if cfg.WhatsApp.Enabled() && cfg.WhatsApp.AppSecret != "" {
		aiassistant.SetWhatsApp(cfg.WhatsApp.PhoneNumberID, cfg.WhatsApp.AccessToken, cfg.WhatsApp.APIVersion, cfg.WhatsApp.DisplayNumber)
		omnichannelHttp.AIInbound = aiassistant.WhatsAppInboundHook()
	} else if cfg.WhatsApp.Enabled() {
		slog.Warn("AI assistant WhatsApp channel disabled: set WHATSAPP_APP_SECRET to verify webhook signatures")
	}
	shipping.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	supplier.NewModule(server.V1, cfg.JWT.Secret, tenantManager, objectStore)
	sales.NewModule(server.V1, cfg.JWT.Secret, tenantManager, objectStore)
	marketplace.NewModule(server.V1, cfg.JWT.Secret, tenantManager, cfg.Frontend.BaseURL, cfg.TikTokShop, cfg.Shopee, cfg.Blibli, cfg.Lazada)
	omnichannel.NewModule(server.V1, cfg.JWT.Secret, tenantManager, notifier, cfg.WhatsApp, db)
	workspace.NewModule(server.V1, cfg.JWT.Secret, cfg.JWT.ExpiresIn, tenantManager)
	loyalty.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	pos.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	crm.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	crmplus.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db, objectStore)
	guestbook.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db)
	guesthygiene.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db)
	project.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	projectcost.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	hrm.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db, objectStore)
	hrops.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db, objectStore)
	leave.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	hrletters.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	server.App.Use("/fingerprint-push", activitylog.Logger(db, tenantManager))
	server.App.Use("/iclock/cdata", activitylog.Logger(db, tenantManager))
	fingerprint.NewModule(server.V1, server.App, cfg.JWT.Secret, tenantManager, db)
	kpi.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	cooperative.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	reimbursement.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	payroll.NewModule(server.V1, cfg.JWT.Secret, tenantManager, objectStore)
	projecttask.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	projectticket.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	finance.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	taxMod := tax.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	companyMod.SetProfileSyncer(func(ctx context.Context, c *companyDomain.Company) {
		tenantDB, err := tenantManager.GetDB(ctx, c.ID)
		if err != nil || tenantDB == nil {
			return
		}
		taxRepo := taxInfra.NewTaxRepository(tenantDB)
		settings, err := taxRepo.GetSettings(ctx)
		if err != nil {
			slog.Warn("company->tax npwp sync: failed to load tax settings", "companyId", c.ID, "error", err)
			return
		}
		if settings == nil {
			if c.TaxID == "" {
				return
			}
			settings = &taxDomain.TaxSettings{
				TaxpayerName: c.Name,
				NPWP:         c.TaxID,
				Address:      c.Address,
				IsPKP:        false,
			}
			settings.ID = uuid.New()
		} else {
			settings.NPWP = c.TaxID
			if settings.TaxpayerName == "" {
				settings.TaxpayerName = c.Name
			}
			if settings.Address == "" {
				settings.Address = c.Address
			}
		}
		if err := taxRepo.SaveSettings(ctx, settings); err != nil {
			slog.Warn("company->tax npwp sync: failed to save tax settings", "companyId", c.ID, "error", err)
		}
	})
	taxMod.SetCompanyNPWPSyncer(func(ctx context.Context, companyID uuid.UUID, npwp string) {
		comp, err := companyMod.Repo.GetByID(ctx, companyID)
		if err != nil || comp == nil || comp.TaxID == npwp {
			return
		}
		comp.TaxID = npwp
		if err := companyMod.Repo.Update(ctx, comp); err != nil {
			slog.Warn("tax->company npwp sync: failed to update company", "companyId", companyID, "error", err)
		}
	})
	inventory.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	procurement.NewModule(server.V1, cfg.JWT.Secret, tenantManager, objectStore)
	banking.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	manufacturing.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	qc.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	warehouse.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	assets.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	contracts.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	commission.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	recruitment.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	lms.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	device.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	goal.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	support.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	todo.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db, objectStore)
	maintenance.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	systemlogs.NewModule(server.V1, cfg.JWT.Secret, tenantManager, db)
	integration.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	report.NewModule(server.V1, cfg.JWT.Secret, tenantManager)
	collaboration.NewModule(db, server.V1, objectStore, cfg.JWT.Secret)
	aiClient := ai.NewClient(cfg.OpenAI)
	docflow.NewModule(db, server.V1, aiClient, objectStore, cfg.JWT.Secret)

	backupStore := storage.NewStreamStorage(cfg.R2, cfg.Backup.R2BucketName, cfg.Storage.LocalDir)
	backupMod := backup.NewModule(
		db,
		server.V1,
		cfg.JWT.Secret,
		cfg.Database,
		cfg.Backup,
		backupStore,
		tenantRegistryRepo,
		&tenantRestoreLifecycle{manager: tenantManager, controlDB: db},
		func(ctx context.Context, compID uuid.UUID) (string, string) {
			comp, err := companyMod.Repo.GetByID(ctx, compID)
			if err != nil || comp == nil {
				return "", ""
			}
			return comp.Code, comp.Name
		},
	)

	// 6. Start HTTP Server with Graceful Shutdown
	if err := server.Start(); err != nil {
		slog.Error("server stopped with error", "error", err)
	}
	backupMod.Stop()
	tenantManager.Close()
}
