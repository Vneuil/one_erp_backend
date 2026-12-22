package qc

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	"github.com/divinecoid/one-backend/internal/modules/qc/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/modules/qc/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "qc",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(
				&domain.QCParameter{},
				&domain.QCInspection{},
				&domain.QCInspectionItem{},
				&domain.PersonalHygieneCheck{},
				&domain.PreOpSanitationCheck{},
				&domain.PackagingQualityCheck{},
				&domain.SupplierArmadaCheck{},
				&domain.RawMaterialIncomingCheck{},
				&domain.SievingMonitoringLog{},
				&domain.MagnetTrapLog{},
				&domain.MagnetTrapMonthlyVerification{},
				&domain.MeshBoltMonitoringLog{},
				&domain.FilterMeshMonitoringLog{},
				&domain.BrontolBladeMonitoringLog{},
				&domain.OvenMonitoringLog{},
				&domain.NeedleMonitoringLog{},
				&domain.ScissorMonitoringLog{},
				&domain.MetalDetectorCleaningLog{},
				&domain.MetalDetectorVerificationLog{},
				&domain.FinishedGoodsInspectionLog{},
				&domain.PackagingLabelCheckLog{},
				&domain.PackagingLabelCheckItem{},
				&domain.ContainerChecklistLog{},
				&domain.BrontolReport{},
				&domain.RejectReturnReport{},
				&domain.SterilizationTempLog{},
				&domain.LiquidPackagingVisualCheck{},
				&domain.LiquidSugarProcessingLog{},
				&domain.LiquidSugarFinishedGoodsLog{},
				&domain.LiquidSugarWashVerification{},
				&domain.LiquidSugarCoolingLog{},
				&domain.DrumClosureMonitoringLog{},
				&domain.EquipmentCleaningLog{},
				&domain.CertificateOfAnalysis{},
				&domain.COAParameterLine{},
			); err != nil {
				return err
			}

			seqTables := []struct {
				table  string
				column string
			}{
				{"qc_inspections", "inspection_no"},
				{"qc_personal_hygiene_checks", "document_no"},
				{"qc_preop_sanitation_checks", "document_no"},
				{"qc_packaging_quality_checks", "document_no"},
				{"qc_supplier_armada_checks", "document_no"},
				{"qc_raw_material_incoming_checks", "document_no"},
				{"qc_sieving_monitoring_logs", "document_no"},
				{"qc_magnet_trap_logs", "document_no"},
				{"qc_magnet_trap_monthly_verifications", "document_no"},
				{"qc_mesh_bolt_monitoring_logs", "document_no"},
				{"qc_filter_mesh_monitoring_logs", "document_no"},
				{"qc_brontol_blade_monitoring_logs", "document_no"},
				{"qc_oven_monitoring_logs", "document_no"},
				{"qc_needle_monitoring_logs", "document_no"},
				{"qc_scissor_monitoring_logs", "document_no"},
				{"qc_metal_detector_cleaning_logs", "document_no"},
				{"qc_metal_detector_verification_logs", "document_no"},
				{"qc_finished_goods_inspection_logs", "document_no"},
				{"qc_packaging_label_checks", "document_no"},
				{"qc_container_checklists", "document_no"},
				{"qc_brontol_reports", "report_no"},
				{"qc_reject_return_reports", "return_no"},
				{"qc_sterilization_temp_logs", "document_no"},
				{"qc_liquid_packaging_visual_checks", "document_no"},
				{"qc_liquid_sugar_processing_logs", "document_no"},
				{"qc_liquid_sugar_finished_goods_logs", "document_no"},
				{"qc_liquid_sugar_wash_verifications", "document_no"},
				{"qc_liquid_sugar_cooling_logs", "document_no"},
				{"qc_drum_closure_monitoring_logs", "document_no"},
				{"qc_equipment_cleaning_logs", "document_no"},
			}
			for _, st := range seqTables {
				if err := docseq.SyncTable(tenantDB, st.table, st.column); err != nil {
					return err
				}
			}
			// Idempotently ensure the editable CMT parameter exists on existing tenants
			var cmtCount int64
			if err := tenantDB.Model(&domain.QCParameter{}).Where("UPPER(process_code) = ?", "CMT").Count(&cmtCount).Error; err == nil && cmtCount == 0 {
				minGauss := 700.0
				_ = tenantDB.Create(&domain.QCParameter{
					ProcessCode:   "CMT",
					Name:          "Kekuatan Magnet Trap (Gauss Meter)",
					ParamType:     domain.ParamTypeNumeric,
					UnitOfMeasure: "mT",
					MinValue:      &minGauss,
					IsGate:        true,
					IsMandatory:   true,
					Description:   "Standar minimum kekuatan magnet trap (Form QC-038-CMT), dapat diubah melalui Parameter Mutu QC",
				}).Error
			}
			// Existing tenants get the product line attributes once; afterwards they are
			// user data and deleted rows are not recreated.
			var lineCount int64
			if err := tenantDB.Unscoped().Model(&domain.QCParameter{}).Where("product_line <> ''").Count(&lineCount).Error; err == nil && lineCount == 0 {
				for _, p := range domain.ProductLineParameters() {
					param := p
					_ = tenantDB.Create(&param).Error
				}
			}
			return nil
		},
		SeedKind: tenantMgr.SeedReference,
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewQCRepository(tenantDB)
			uc := application.NewQCUseCase(repo)
			return uc.SeedDefaultParameters(docseq.WithDB(context.Background(), tenantDB))
		},
	})

	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.MagnetTrapLogDocumentType,
		Module:              "qc",
		Label:               "Pengukuran Kekuatan Magnet (CMT)",
		ShortCode:           "CMT",
		RequiresAmountRange: false,
		BadgeTone:           "teal",
		DetailRoute:         "/qc/sieving?tab=cmt&id={id}",
	})
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.MagnetTrapMonthlyDocumentType,
		Module:              "qc",
		Label:               "Verifikasi Bulanan Kekuatan Magnet (CMT)",
		ShortCode:           "CMT-BLN",
		RequiresAmountRange: false,
		BadgeTone:           "indigo",
		DetailRoute:         "/qc/sieving?tab=cmt&monthlyId={id}",
	})

	approvalApp.RegisterCallbackFactory(application.MagnetTrapLogDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewQCRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		uc := application.NewQCUseCase(repo, application.WithApprovalUseCase(approvalApp.NewApprovalUseCase(approvalRepo)))
		return application.NewMagnetTrapLogApprovalCallback(uc)
	})
	approvalApp.RegisterCallbackFactory(application.MagnetTrapMonthlyDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewQCRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		uc := application.NewQCUseCase(repo, application.WithApprovalUseCase(approvalApp.NewApprovalUseCase(approvalRepo)))
		return application.NewMagnetTrapMonthlyApprovalCallback(uc)
	})

	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.SievingLogDocumentType,
		Module:              "qc",
		Label:               "Monitoring Proses Ayak (MNA)",
		ShortCode:           "MNA",
		RequiresAmountRange: false,
		BadgeTone:           "emerald",
		DetailRoute:         "/qc/sieving?tab=mna&id={id}",
	})
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.MeshBoltLogDocumentType,
		Module:              "qc",
		Label:               "Monitoring Mur & Baut (MNM)",
		ShortCode:           "MNM",
		RequiresAmountRange: false,
		BadgeTone:           "amber",
		DetailRoute:         "/qc/sieving?tab=mnm&id={id}",
	})
	approvalApp.RegisterCallbackFactory(application.SievingLogDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewQCRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		uc := application.NewQCUseCase(repo, application.WithApprovalUseCase(approvalApp.NewApprovalUseCase(approvalRepo)))
		return application.NewSievingLogApprovalCallback(uc)
	})
	approvalApp.RegisterCallbackFactory(application.MeshBoltLogDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewQCRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		uc := application.NewQCUseCase(repo, application.WithApprovalUseCase(approvalApp.NewApprovalUseCase(approvalRepo)))
		return application.NewMeshBoltLogApprovalCallback(uc)
	})

	handler := http.NewHandler()
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("quality control (qc) module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
