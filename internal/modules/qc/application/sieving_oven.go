package application

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/doclock"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// ─────────────────────────────────────────────────────────────────────────────
// Sieving Monitoring (MNA — Form QC-009-MNA.01)
// ─────────────────────────────────────────────────────────────────────────────

func normalizeMNACategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "oven", "matang", "cooked":
		return "Oven"
	case "mentah", "raw", "":
		return "Mentah"
	default:
		return strings.TrimSpace(raw)
	}
}

func (uc *qcUseCase) CreateSievingLog(ctx context.Context, dto CreateSievingLogDTO) (*domain.SievingMonitoringLog, error) {
	if strings.TrimSpace(dto.MachineNo) == "" {
		return nil, apperrors.NewBadRequest("Nomor mesin wajib diisi")
	}
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	if strings.TrimSpace(dto.ProductName) == "" {
		return nil, apperrors.NewBadRequest("Nama produk wajib diisi")
	}
	if strings.TrimSpace(dto.BatchNo) == "" {
		return nil, apperrors.NewBadRequest("Nomor batch wajib diisi")
	}
	if strings.TrimSpace(dto.InitialPICName) == "" {
		return nil, apperrors.NewBadRequest("Nama PIC awal wajib diisi")
	}

	month := dto.CheckMonth
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}
	category := normalizeMNACategory(dto.Category)
	meshSize := strings.TrimSpace(dto.MeshSize)
	if meshSize == "" {
		return nil, apperrors.NewBadRequest("Ukuran mesh wajib diisi")
	}

	docNo, err := docseq.Next(ctx, uc.repo, "MNA", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen MNA")
	}

	initCond := strings.TrimSpace(dto.InitialCondition)
	finalCond := strings.TrimSpace(dto.FinalCondition)

	initPassed := true
	if dto.InitialQCPassed != nil {
		initPassed = *dto.InitialQCPassed
	}
	finalPassed := true
	if dto.FinalQCPassed != nil {
		finalPassed = *dto.FinalQCPassed
	}

	status := dto.OverallStatus
	if status == "" {
		if !initPassed || !finalPassed {
			status = "action_required"
		} else {
			status = "passed"
		}
	}

	docCode := strings.TrimSpace(dto.DocumentCode)
	if docCode == "" {
		docCode = "QC-009-MNA"
	}
	revCode := strings.TrimSpace(dto.RevisionCode)
	if revCode == "" {
		revCode = "01"
	}
	ftStatus := strings.TrimSpace(dto.FairtradeStatus)

	item := &domain.SievingMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:      docCode,
		RevisionCode:      revCode,
		FairtradeStatus:   ftStatus,
		Certifications:    dto.Certifications,
		MachineNo:         dto.MachineNo,
		CheckMonth:        month,
		CheckDate:         dto.CheckDate,
		Category:          category,
		ProductionOrderID: dto.ProductionOrderID,
		ProductionStepID:  dto.ProductionStepID,
		RequisitionID:     dto.RequisitionID,
		ProductID:         dto.ProductID,
		ProductName:       dto.ProductName,
		BatchNo:           dto.BatchNo,
		OvenDate:          dto.OvenDate,
		MeshSize:          meshSize,
		InitialCondition:  initCond,
		InitialFindings:   dto.InitialFindings,
		InitialAction:     dto.InitialAction,
		InitialPICName:    dto.InitialPICName,
		InitialQCName:     dto.InitialQCName,
		InitialQCPassed:   initPassed,
		FinalCondition:    finalCond,
		FinalFindings:     dto.FinalFindings,
		FinalAction:       dto.FinalAction,
		FinalPICName:      dto.FinalPICName,
		FinalQCName:       dto.FinalQCName,
		FinalQCPassed:     finalPassed,
		OverallStatus:     status,
		Notes:             dto.Notes,
	}

	if err := uc.repo.CreateSievingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan monitoring proses ayak")
	}

	if item.OverallStatus == "failed" || !item.InitialQCPassed || !item.FinalQCPassed {
		matType := "BM"
		if item.Category == "Oven" {
			matType = "BO"
		}
		defect := "Gagal QC Ayak: " + item.InitialFindings
		if item.FinalFindings != "" {
			defect += "; " + item.FinalFindings
		}
		if defect == "Gagal QC Ayak: " {
			defect = "Kondisi saringan ayak tidak lolos standar"
		}
		_, _ = uc.AutoCreateBrontolOnQCFailure(ctx, AutoBrontolTrigger{
			SourceStage:        domain.StageSieving,
			SourceInspectionID: &item.ID,
			SourceInspectionNo: item.DocumentNo,
			ProductionOrderID:  item.ProductionOrderID,
			ProductID:          item.ProductID,
			ProductName:        item.ProductName,
			BatchNo:            item.BatchNo,
			MachineNo:          item.MachineNo,
			MeshSize:           item.MeshSize,
			MaterialType:       matType,
			DefectReason:       defect,
			ActionDisposition:  domain.ActionRework,
			OperatorName:       item.InitialPICName,
			QCInspectorName:    item.InitialQCName,
			Notes:              item.Notes,
		})
	}

	return item, nil
}

func (uc *qcUseCase) GetSievingLogByID(ctx context.Context, id uuid.UUID) (*domain.SievingMonitoringLog, error) {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses ayak tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListSievingLogs(ctx context.Context, month string, category string, machineNo string, batchNo string) ([]domain.SievingMonitoringLog, error) {
	list, err := uc.repo.ListSievingLogs(ctx, month, category, machineNo, batchNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar monitoring proses ayak")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateSievingLog(ctx context.Context, id uuid.UUID, dto UpdateSievingLogDTO) (*domain.SievingMonitoringLog, error) {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses ayak tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.DocumentCode != "" {
		item.DocumentCode = dto.DocumentCode
	} else if item.DocumentCode == "" {
		item.DocumentCode = "QC-009-MNA"
	}
	if dto.RevisionCode != "" {
		item.RevisionCode = dto.RevisionCode
	}
	if dto.FairtradeStatus != "" {
		item.FairtradeStatus = dto.FairtradeStatus
	}
	if dto.Certifications != "" {
		item.Certifications = dto.Certifications
	}
	if dto.MachineNo != "" {
		item.MachineNo = dto.MachineNo
	}
	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
	}
	if dto.Category != "" {
		item.Category = normalizeMNACategory(dto.Category)
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductionStepID != nil {
		item.ProductionStepID = dto.ProductionStepID
	}
	if dto.RequisitionID != nil {
		item.RequisitionID = dto.RequisitionID
	}
	if dto.ProductID != nil {
		item.ProductID = dto.ProductID
	}
	if dto.ProductName != "" {
		item.ProductName = dto.ProductName
	}
	if dto.BatchNo != "" {
		item.BatchNo = dto.BatchNo
	}
	if dto.OvenDate != "" {
		item.OvenDate = dto.OvenDate
	}
	if dto.MeshSize != "" {
		item.MeshSize = dto.MeshSize
	}
	if dto.InitialCondition != "" {
		item.InitialCondition = dto.InitialCondition
	}
	if dto.InitialFindings != "" {
		item.InitialFindings = dto.InitialFindings
	}
	if dto.InitialAction != "" {
		item.InitialAction = dto.InitialAction
	}
	if dto.InitialPICName != "" {
		item.InitialPICName = dto.InitialPICName
	}
	if dto.InitialQCName != "" {
		item.InitialQCName = dto.InitialQCName
	}
	if dto.InitialQCPassed != nil {
		item.InitialQCPassed = *dto.InitialQCPassed
	}
	if dto.FinalCondition != "" {
		item.FinalCondition = dto.FinalCondition
	}
	if dto.FinalFindings != "" {
		item.FinalFindings = dto.FinalFindings
	}
	if dto.FinalAction != "" {
		item.FinalAction = dto.FinalAction
	}
	if dto.FinalPICName != "" {
		item.FinalPICName = dto.FinalPICName
	}
	if dto.FinalQCName != "" {
		item.FinalQCName = dto.FinalQCName
	}
	if dto.FinalQCPassed != nil {
		item.FinalQCPassed = *dto.FinalQCPassed
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}

	if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui data monitoring proses ayak")
	}
	return item, nil
}

const (
	SievingLogDocumentType  = "qc_sieving_mna"
	MeshBoltLogDocumentType = "qc_mesh_bolt_mnm"
)

func (uc *qcUseCase) DeleteSievingLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetSievingLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteSievingLog(ctx, id)
}

func (uc *qcUseCase) SubmitSievingLog(ctx context.Context, id uuid.UUID) (*domain.SievingMonitoringLog, error) {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses ayak (MNA) tidak ditemukan")
	}
	if item.ApprovalStatus == "approved" || item.IsPosted() {
		return nil, apperrors.NewConflict("Dokumen MNA sudah diverifikasi QA dan dikunci")
	}
	if item.ApprovalStatus == "pending_qc" || item.ApprovalStatus == "pending_approval" {
		return nil, apperrors.NewConflict("Dokumen MNA sudah diajukan dan menunggu monitoring QC")
	}

	actorName := actor.DisplayNameFrom(ctx)
	if actorName == "" {
		actorName = item.InitialPICName
	}
	actorEmail := actor.EmailFrom(ctx)
	now := time.Now()
	uid := actor.UserIDFrom(ctx)
	var requesterID *uuid.UUID
	if uid != uuid.Nil {
		requesterID = &uid
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		summary := fmt.Sprintf("%s • %s • %s (%s)", item.CheckDate, item.MachineNo, item.ProductName, item.BatchNo)
		if res, subErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   SievingLogDocumentType,
			DocumentID:     item.ID,
			DocumentNumber: item.DocumentNo,
			Summary:        summary,
			RequesterID:    requesterID,
			RequesterName:  actorName,
			RequesterEmail: actorEmail,
		}); subErr == nil && res != nil && res.RequiresApproval {
			requiresApproval = true
		} else if subErr != nil {
			return nil, subErr
		}
	}

	item.SubmittedBy = actorName
	item.SubmittedByEmail = actorEmail
	item.SubmittedAt = &now
	item.RejectionReason = ""
	if requiresApproval {
		item.ApprovalStatus = "pending_approval"
	} else {
		item.ApprovalStatus = "pending_qc"
	}
	if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengajukan dokumen MNA")
	}
	return item, nil
}

func (uc *qcUseCase) ApproveSievingLog(ctx context.Context, id uuid.UUID, comments string) (*domain.SievingMonitoringLog, error) {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses ayak (MNA) tidak ditemukan")
	}
	actorName := actor.DisplayNameFrom(ctx)
	now := time.Now()

	if item.ApprovalStatus == "pending_approval" && uc.approvalUC != nil {
		req, rErr := uc.approvalUC.GetActiveRequestForDocument(ctx, SievingLogDocumentType, id)
		if rErr == nil && req != nil {
			if _, err := uc.approvalUC.ApproveStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: primaryActorRole(ctx),
				Comments:  strings.TrimSpace(comments),
			}); err != nil {
				return nil, err
			}
			return uc.repo.GetSievingLogByID(ctx, id)
		}
	}

	switch item.ApprovalStatus {
	case "pending_qc", "pending_approval":
		item.QCMonitoredBy = actorName
		item.QCMonitoredAt = &now
		if item.InitialQCName == "" {
			item.InitialQCName = actorName
		}
		if item.FinalQCName == "" {
			item.FinalQCName = actorName
		}
		if strings.TrimSpace(comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(comments)
		}
		item.ApprovalStatus = "qc_monitored"
		item.RejectionReason = ""
	case "qc_monitored":
		item.QAVerifiedBy = actorName
		item.QAVerifiedAt = &now
		item.ApprovalStatus = "approved"
		item.RejectionReason = ""
		item.MarkPosted(actorName)
	default:
		return nil, apperrors.NewConflict("Dokumen MNA harus diajukan terlebih dahulu sebelum dimonitor/diverifikasi")
	}

	if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memproses approval MNA")
	}
	return item, nil
}

func (uc *qcUseCase) RejectSievingLog(ctx context.Context, id uuid.UUID, reason string) (*domain.SievingMonitoringLog, error) {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses ayak (MNA) tidak ditemukan")
	}
	actorName := actor.DisplayNameFrom(ctx)
	if item.ApprovalStatus == "pending_approval" && uc.approvalUC != nil {
		req, rErr := uc.approvalUC.GetActiveRequestForDocument(ctx, SievingLogDocumentType, id)
		if rErr == nil && req != nil {
			if _, err := uc.approvalUC.RejectStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: primaryActorRole(ctx),
				Comments:  strings.TrimSpace(reason),
			}); err != nil {
				return nil, err
			}
			return uc.repo.GetSievingLogByID(ctx, id)
		}
	}
	if item.ApprovalStatus == "approved" || item.IsPosted() {
		return nil, apperrors.NewConflict("Dokumen MNA sudah final dan tidak dapat ditolak")
	}
	item.ApprovalStatus = "rejected"
	item.RejectionReason = strings.TrimSpace(reason)
	item.DocumentStatus = types.DocStatusDraft
	item.PostedAt = nil
	item.PostedBy = ""
	if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menolak dokumen MNA")
	}
	return item, nil
}

func (uc *qcUseCase) OnSievingStepApproved(ctx context.Context, id uuid.UUID, step approvalApp.StepResponseDTO) error {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return err
	}
	actedAt := time.Now()
	if step.ActedAt != nil {
		actedAt = *step.ActedAt
	}
	name := strings.TrimSpace(step.ActedByName)
	if item.QCMonitoredAt == nil {
		if name != "" {
			item.QCMonitoredBy = name
			if item.InitialQCName == "" {
				item.InitialQCName = name
			}
		}
		item.QCMonitoredAt = &actedAt
		if strings.TrimSpace(step.Comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(step.Comments)
		}
		item.ApprovalStatus = "qc_monitored"
	} else {
		if name != "" {
			item.QAVerifiedBy = name
		}
		item.QAVerifiedAt = &actedAt
	}
	return uc.repo.UpdateSievingLog(ctx, item)
}

func (uc *qcUseCase) FinalizeSievingApproved(ctx context.Context, id uuid.UUID, actorName string, comments string) error {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now()
	resolved := strings.TrimSpace(actorName)
	if resolved == "" {
		resolved = actor.DisplayNameFrom(ctx)
	}
	if item.QCMonitoredAt == nil {
		item.QCMonitoredBy = resolved
		item.QCMonitoredAt = &now
		if strings.TrimSpace(comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(comments)
		}
	} else {
		item.QAVerifiedBy = resolved
		item.QAVerifiedAt = &now
	}
	item.ApprovalStatus = "approved"
	item.RejectionReason = ""
	item.MarkPosted(resolved)
	return uc.repo.UpdateSievingLog(ctx, item)
}

func (uc *qcUseCase) FinalizeSievingRejected(ctx context.Context, id uuid.UUID, reason string, actorName string) error {
	item, err := uc.repo.GetSievingLogByID(ctx, id)
	if err != nil {
		return err
	}
	item.ApprovalStatus = "rejected"
	item.RejectionReason = strings.TrimSpace(reason)
	item.DocumentStatus = types.DocStatusDraft
	item.PostedAt = nil
	item.PostedBy = ""
	return uc.repo.UpdateSievingLog(ctx, item)
}

// ─────────────────────────────────────────────────────────────────────────────
// Magnet Trap (CMT — Form QC-038-CMT)
// ─────────────────────────────────────────────────────────────────────────────

const MagnetTrapLogDocumentType = "qc_magnet_trap_log"

func (uc *qcUseCase) resolveMagnetTrapMinThreshold(ctx context.Context) (float64, string, error) {
	params, err := uc.repo.ListParameters(ctx, nil, "CMT")
	if err != nil {
		return 0, "", apperrors.NewInternal(err, "Gagal membaca parameter standar magnet trap")
	}
	for _, p := range params {
		if p.ParamType == domain.ParamTypeNumeric && p.MinValue != nil {
			unit := strings.TrimSpace(p.UnitOfMeasure)
			if unit == "" {
				unit = "mT"
			}
			return *p.MinValue, unit, nil
		}
	}
	return 0, "", apperrors.NewBadRequest("Parameter standar kekuatan magnet (ProcessCode: CMT) belum dikonfigurasi di Parameter Mutu QC")
}

func calculateMagnetTrapGauss(points []float64, minThreshold float64) (float64, bool) {
	if len(points) == 0 {
		return 0, false
	}
	var sum float64
	powerSufficient := true
	for _, p := range points {
		sum += p
		if p < minThreshold {
			powerSufficient = false
		}
	}
	avg := math.Round((sum/float64(len(points)))*100) / 100
	return avg, powerSufficient
}

func syncLegacyGaussPoints(item *domain.MagnetTrapLog, points []float64) {
	copied := make([]float64, len(points))
	copy(copied, points)
	item.GaussPoints = copied

	item.GaussPoint1 = 0
	item.GaussPoint2 = 0
	item.GaussPoint3 = 0
	if len(copied) > 0 {
		item.GaussPoint1 = copied[0]
	}
	if len(copied) > 1 {
		item.GaussPoint2 = copied[1]
	}
	if len(copied) > 2 {
		item.GaussPoint3 = copied[2]
	}
}

func ensureMagnetTrapGaussPoints(item *domain.MagnetTrapLog) {
	if len(item.GaussPoints) == 0 {
		item.GaussPoints = []float64{item.GaussPoint1, item.GaussPoint2, item.GaussPoint3}
	}
}

func primaryActorRole(ctx context.Context) string {
	roles := actor.RolesFrom(ctx)
	if len(roles) > 0 {
		return roles[0]
	}
	return ""
}

func (uc *qcUseCase) CreateMagnetTrapLog(ctx context.Context, dto CreateMagnetTrapLogDTO) (*domain.MagnetTrapLog, error) {
	if strings.TrimSpace(dto.MachineNo) == "" {
		return nil, apperrors.NewBadRequest("Nomor mesin wajib diisi")
	}
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	room := strings.TrimSpace(dto.Room)
	if room == "" {
		return nil, apperrors.NewBadRequest("Ruangan wajib diisi")
	}

	picName := strings.TrimSpace(dto.PICName)
	if picName == "" {
		picName = actor.DisplayNameFrom(ctx)
	}
	if picName == "" {
		return nil, apperrors.NewBadRequest("Nama pelaksana / PIC wajib diisi")
	}
	picResponsible := strings.TrimSpace(dto.PICResponsible)
	if picResponsible == "" {
		picResponsible = picName
	}

	month := strings.TrimSpace(dto.CheckMonth)
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}

	if locked, err := uc.repo.HasApprovedMonthlyVerificationForPeriod(ctx, month, room); err == nil && locked && !doclock.CanOverrideFinal(ctx) {
		return nil, apperrors.NewConflict(fmt.Sprintf("Periode bulan %s untuk ruangan %s sudah diverifikasi bulanan dan dikunci", month, room))
	}

	minThreshold, unit, err := uc.resolveMagnetTrapMinThreshold(ctx)
	if err != nil {
		return nil, err
	}

	docNo, err := docseq.Next(ctx, uc.repo, "CMT", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen CMT")
	}

	isClean := true
	if dto.IsClean != nil {
		isClean = *dto.IsClean
	}
	qcPassed := true
	if dto.QCPassed != nil {
		qcPassed = *dto.QCPassed
	}

	// Gauss meter calculations using dynamic threshold from qc_parameters
	var points []float64
	if len(dto.GaussPoints) > 0 {
		points = make([]float64, len(dto.GaussPoints))
		copy(points, dto.GaussPoints)
	} else {
		points = []float64{dto.GaussPoint1, dto.GaussPoint2, dto.GaussPoint3}
	}

	avg, powerSufficient := calculateMagnetTrapGauss(points, minThreshold)

	status := "cleared"
	if !powerSufficient {
		status = "warning"
	} else if !isClean || !qcPassed {
		status = "action_required"
	}

	var qaVerifiedBy string
	var qaAt *time.Time
	if strings.TrimSpace(dto.QAVerifiedBy) != "" && doclock.CanOverrideFinal(ctx) {
		qaVerifiedBy = strings.TrimSpace(dto.QAVerifiedBy)
		now := time.Now()
		qaAt = &now
	}

	item := &domain.MagnetTrapLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:       "QC-038-CMT",
		RevisionCode:       "00",
		CheckMonth:         month,
		CheckDate:          dto.CheckDate,
		Room:               room,
		MachineNo:          dto.MachineNo,
		PICResponsible:     picResponsible,
		ProductionOrderID:  dto.ProductionOrderID,
		ProductionStepID:   dto.ProductionStepID,
		BatchNo:            dto.BatchNo,
		IsClean:            isClean,
		GaussAverage:       avg,
		MinGaussThreshold:  minThreshold,
		IsPowerSufficient:  powerSufficient,
		ForeignMatterFound: dto.ForeignMatterFound,
		Issues:             dto.Issues,
		ActionTaken:        dto.ActionTaken,
		PICName:            picName,
		QCName:             dto.QCName,
		QCPassed:           qcPassed,
		QAVerifiedBy:       qaVerifiedBy,
		QAVerifiedAt:       qaAt,
		ApprovalStatus:     "draft",
		OverallStatus:      status,
		Notes:              dto.Notes,
	}
	syncLegacyGaussPoints(item, points)

	if err := uc.repo.CreateMagnetTrapLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat pemakaian magnet trap")
	}

	if !item.QCPassed || !item.IsPowerSufficient || item.OverallStatus == "warning" || item.OverallStatus == "replaced" {
		defect := "Magnet Trap: " + item.Issues
		if item.ForeignMatterFound != "" {
			defect += "; Benda Asing: " + item.ForeignMatterFound
		}
		if defect == "Magnet Trap: " {
			defect = fmt.Sprintf("Kekuatan magnet trap tidak mencukupi standar (di bawah %.0f %s)", minThreshold, unit)
		}
		matType := "BM"
		if strings.Contains(strings.ToLower(item.Room), "matang") {
			matType = "BO"
		}
		_, _ = uc.AutoCreateBrontolOnQCFailure(ctx, AutoBrontolTrigger{
			SourceStage:        domain.StageMagnetTrap,
			SourceInspectionID: &item.ID,
			SourceInspectionNo: item.DocumentNo,
			ProductionOrderID:  item.ProductionOrderID,
			BatchNo:            item.BatchNo,
			ProductName:        "Line " + item.Room,
			MachineNo:          item.MachineNo,
			MaterialType:       matType,
			DefectReason:       defect,
			ActionDisposition:  domain.ActionHold,
			OperatorName:       item.PICName,
			QCInspectorName:    item.QCName,
			Notes:              item.Notes,
		})
	}

	return item, nil
}

func (uc *qcUseCase) GetMagnetTrapLogByID(ctx context.Context, id uuid.UUID) (*domain.MagnetTrapLog, error) {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
	}
	ensureMagnetTrapGaussPoints(item)
	return item, nil
}

func (uc *qcUseCase) ListMagnetTrapLogs(ctx context.Context, month string, room string, machineNo string) ([]domain.MagnetTrapLog, error) {
	list, err := uc.repo.ListMagnetTrapLogs(ctx, month, room, machineNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar pemakaian magnet trap")
	}
	for i := range list {
		ensureMagnetTrapGaussPoints(&list[i])
	}
	return list, nil
}

func (uc *qcUseCase) UpdateMagnetTrapLog(ctx context.Context, id uuid.UUID, dto UpdateMagnetTrapLogDTO) (*domain.MagnetTrapLog, error) {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}
	if item.ApprovalStatus == "pending_approval" && !doclock.CanOverrideFinal(ctx) {
		return nil, apperrors.NewConflict("Dokumen sedang menunggu proses monitoring/approval dan tidak dapat diubah")
	}
	if locked, err := uc.repo.HasApprovedMonthlyVerificationForPeriod(ctx, item.CheckMonth, item.Room); err == nil && locked && !doclock.CanOverrideFinal(ctx) {
		return nil, apperrors.NewConflict(fmt.Sprintf("Periode bulan %s untuk ruangan %s sudah diverifikasi bulanan dan dikunci", item.CheckMonth, item.Room))
	}

	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
		if dto.CheckMonth == "" && len(dto.CheckDate) >= 7 {
			item.CheckMonth = dto.CheckDate[:7]
		}
	}
	if dto.Room != "" {
		item.Room = dto.Room
	}
	if dto.MachineNo != "" {
		item.MachineNo = dto.MachineNo
	}
	if dto.PICResponsible != "" {
		item.PICResponsible = dto.PICResponsible
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductionStepID != nil {
		item.ProductionStepID = dto.ProductionStepID
	}
	if dto.BatchNo != "" {
		item.BatchNo = dto.BatchNo
	}
	if dto.IsClean != nil {
		item.IsClean = *dto.IsClean
	}
	if len(dto.GaussPoints) > 0 {
		syncLegacyGaussPoints(item, dto.GaussPoints)
	} else if dto.GaussPoint1 != nil || dto.GaussPoint2 != nil || dto.GaussPoint3 != nil {
		if dto.GaussPoint1 != nil {
			item.GaussPoint1 = *dto.GaussPoint1
		}
		if dto.GaussPoint2 != nil {
			item.GaussPoint2 = *dto.GaussPoint2
		}
		if dto.GaussPoint3 != nil {
			item.GaussPoint3 = *dto.GaussPoint3
		}
		if len(item.GaussPoints) >= 3 {
			item.GaussPoints[0] = item.GaussPoint1
			item.GaussPoints[1] = item.GaussPoint2
			item.GaussPoints[2] = item.GaussPoint3
		} else {
			item.GaussPoints = []float64{item.GaussPoint1, item.GaussPoint2, item.GaussPoint3}
		}
	}

	effectivePoints := item.GaussPoints
	if len(effectivePoints) == 0 {
		effectivePoints = []float64{item.GaussPoint1, item.GaussPoint2, item.GaussPoint3}
	}
	minThreshold := item.MinGaussThreshold
	if minThreshold <= 0 {
		resolved, _, paramErr := uc.resolveMagnetTrapMinThreshold(ctx)
		if paramErr != nil {
			return nil, paramErr
		}
		minThreshold = resolved
		item.MinGaussThreshold = resolved
	}
	item.GaussAverage, item.IsPowerSufficient = calculateMagnetTrapGauss(effectivePoints, minThreshold)

	if dto.ForeignMatterFound != "" {
		item.ForeignMatterFound = dto.ForeignMatterFound
	}
	if dto.Issues != "" {
		item.Issues = dto.Issues
	}
	if dto.ActionTaken != "" {
		item.ActionTaken = dto.ActionTaken
	}
	if dto.PICName != "" {
		item.PICName = dto.PICName
	}
	if dto.QCName != "" {
		item.QCName = dto.QCName
	}
	if dto.QCPassed != nil {
		item.QCPassed = *dto.QCPassed
	}
	if dto.QAVerifiedBy != "" && doclock.CanOverrideFinal(ctx) {
		item.QAVerifiedBy = dto.QAVerifiedBy
		now := time.Now()
		item.QAVerifiedAt = &now
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else if !item.IsPowerSufficient {
		item.OverallStatus = "warning"
	} else if !item.IsClean || !item.QCPassed {
		item.OverallStatus = "action_required"
	} else {
		item.OverallStatus = "cleared"
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}
	if strings.EqualFold(item.ApprovalStatus, "rejected") {
		item.ApprovalStatus = "revised"
		item.RejectionReason = ""
	}

	if err := uc.repo.UpdateMagnetTrapLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan magnet trap")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteMagnetTrapLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetMagnetTrapLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
		if existing.ApprovalStatus == "pending_approval" && !doclock.CanOverrideFinal(ctx) {
			return apperrors.NewConflict("Dokumen sedang menunggu proses monitoring/approval dan tidak dapat dihapus")
		}
		if existing.MonthlyVerificationID != nil && !doclock.CanOverrideFinal(ctx) {
			return apperrors.NewConflict("Dokumen sudah terhubung dengan rekap verifikasi bulanan")
		}
	}
	return uc.repo.DeleteMagnetTrapLog(ctx, id)
}

func (uc *qcUseCase) SubmitMagnetTrapLog(ctx context.Context, id uuid.UUID) (*MagnetTrapActionResponseDTO, error) {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
	}
	ensureMagnetTrapGaussPoints(item)
	if item.ApprovalStatus == "pending_approval" {
		return nil, apperrors.NewConflict("Dokumen sudah diajukan dan sedang menunggu monitoring/approval")
	}
	if item.ApprovalStatus == "approved" || item.IsPosted() {
		return nil, apperrors.NewConflict("Dokumen sudah selesai dimonitor/disetujui")
	}
	if item.ApprovalStatus != "draft" && item.ApprovalStatus != "revised" && item.ApprovalStatus != "" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Dokumen dengan status %s harus direvisi terlebih dahulu sebelum diajukan ulang", item.ApprovalStatus))
	}
	if locked, lockErr := uc.repo.HasApprovedMonthlyVerificationForPeriod(ctx, item.CheckMonth, item.Room); lockErr == nil && locked && !doclock.CanOverrideFinal(ctx) {
		return nil, apperrors.NewConflict(fmt.Sprintf("Periode bulan %s untuk ruangan %s sudah diverifikasi bulanan dan dikunci", item.CheckMonth, item.Room))
	}

	actorName := actor.DisplayNameFrom(ctx)
	if actorName == "" {
		actorName = item.PICName
	}
	actorEmail := actor.EmailFrom(ctx)
	uid := actor.UserIDFrom(ctx)
	var requesterID *uuid.UUID
	if uid != uuid.Nil {
		requesterID = &uid
	}

	var reqResp interface{}
	requiresApproval := false
	if uc.approvalUC != nil {
		_, cmtUnit, _ := uc.resolveMagnetTrapMinThreshold(ctx)
		if cmtUnit == "" {
			cmtUnit = "mT"
		}
		summary := fmt.Sprintf("%s • %s • %s • Rata-rata %.2f %s", item.CheckDate, item.Room, item.MachineNo, item.GaussAverage, cmtUnit)
		submitRes, subErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   MagnetTrapLogDocumentType,
			DocumentID:     item.ID,
			DocumentNumber: item.DocumentNo,
			Amount:         0,
			Summary:        summary,
			RequesterID:    requesterID,
			RequesterName:  actorName,
			RequesterEmail: actorEmail,
		})
		if subErr != nil {
			return nil, subErr
		}
		if submitRes != nil && submitRes.RequiresApproval {
			requiresApproval = true
			reqResp = submitRes.Request
		}
	}

	now := time.Now()
	item.SubmittedBy = actorName
	item.SubmittedByEmail = actorEmail
	item.SubmittedAt = &now
	item.RejectionReason = ""

	if requiresApproval {
		item.ApprovalStatus = "pending_approval"
	} else {
		item.ApprovalStatus = "approved"
		item.QCName = actorName
		item.QCMonitoredAt = &now
		item.MarkPosted(actorName)
	}

	if err := uc.repo.UpdateMagnetTrapLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui status pengajuan magnet trap")
	}

	return &MagnetTrapActionResponseDTO{
		Log:             item,
		ApprovalStatus:  item.ApprovalStatus,
		ApprovalRequest: reqResp,
	}, nil
}

func (uc *qcUseCase) ApproveMagnetTrapLog(ctx context.Context, id uuid.UUID, dto ApproveMagnetTrapLogDTO) (*MagnetTrapActionResponseDTO, error) {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
	}
	if item.ApprovalStatus != "pending_approval" {
		return nil, apperrors.NewConflict("Dokumen magnet trap tidak dalam status menunggu persetujuan")
	}
	if uc.approvalUC == nil {
		return nil, apperrors.NewInternal(nil, "Approval engine belum terhubung")
	}
	req, err := uc.approvalUC.GetActiveRequestForDocument(ctx, MagnetTrapLogDocumentType, id)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permintaan approval aktif tidak ditemukan untuk dokumen ini")
	}

	// Apply optional QC monitoring updates before advancing the workflow step
	dirty := false
	if dto.QCPassed != nil {
		item.QCPassed = *dto.QCPassed
		dirty = true
	}
	if strings.TrimSpace(dto.ActionTaken) != "" {
		item.ActionTaken = strings.TrimSpace(dto.ActionTaken)
		dirty = true
	}
	if strings.TrimSpace(dto.Issues) != "" {
		item.Issues = strings.TrimSpace(dto.Issues)
		dirty = true
	}
	if dirty {
		if !item.IsPowerSufficient {
			item.OverallStatus = "warning"
		} else if !item.IsClean || !item.QCPassed {
			item.OverallStatus = "action_required"
		} else {
			item.OverallStatus = "cleared"
		}
		if err := uc.repo.UpdateMagnetTrapLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menyimpan catatan monitoring")
		}
	}

	updatedReq, err := uc.approvalUC.ApproveStep(ctx, req.ID, approvalApp.ActOnStepDTO{
		ActorName: actor.DisplayNameFrom(ctx),
		ActorRole: primaryActorRole(ctx),
		Comments:  strings.TrimSpace(dto.Comments),
	})
	if err != nil {
		return nil, err
	}

	reloaded, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err == nil && reloaded != nil {
		ensureMagnetTrapGaussPoints(reloaded)
		item = reloaded
	}
	return &MagnetTrapActionResponseDTO{
		Log:             item,
		ApprovalStatus:  item.ApprovalStatus,
		ApprovalRequest: updatedReq,
	}, nil
}

func (uc *qcUseCase) RejectMagnetTrapLog(ctx context.Context, id uuid.UUID, dto RejectQCApprovalDTO) (*MagnetTrapActionResponseDTO, error) {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
	}
	if item.ApprovalStatus != "pending_approval" {
		return nil, apperrors.NewConflict("Dokumen magnet trap tidak dalam status menunggu persetujuan")
	}
	if uc.approvalUC == nil {
		return nil, apperrors.NewInternal(nil, "Approval engine belum terhubung")
	}
	req, err := uc.approvalUC.GetActiveRequestForDocument(ctx, MagnetTrapLogDocumentType, id)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permintaan approval aktif tidak ditemukan untuk dokumen ini")
	}

	updatedReq, err := uc.approvalUC.RejectStep(ctx, req.ID, approvalApp.ActOnStepDTO{
		ActorName: actor.DisplayNameFrom(ctx),
		ActorRole: primaryActorRole(ctx),
		Comments:  strings.TrimSpace(dto.Comments),
	})
	if err != nil {
		return nil, err
	}

	reloaded, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err == nil && reloaded != nil {
		ensureMagnetTrapGaussPoints(reloaded)
		item = reloaded
	}
	return &MagnetTrapActionResponseDTO{
		Log:             item,
		ApprovalStatus:  item.ApprovalStatus,
		ApprovalRequest: updatedReq,
	}, nil
}

func (uc *qcUseCase) OnMagnetTrapStepApproved(ctx context.Context, id uuid.UUID, step approvalApp.StepResponseDTO) error {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return err
	}
	actedAt := time.Now()
	if step.ActedAt != nil {
		actedAt = *step.ActedAt
	}
	name := strings.TrimSpace(step.ActedByName)
	// Level 1 stamps QC monitoring; Level 2 (when QC monitoring already recorded) stamps QA verification without overwriting QCName.
	if item.QCMonitoredAt == nil {
		if name != "" {
			item.QCName = name
		}
		item.QCMonitoredAt = &actedAt
		if strings.TrimSpace(step.Comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(step.Comments)
		}
	} else {
		if name != "" {
			item.QAVerifiedBy = name
		}
		item.QAVerifiedAt = &actedAt
	}
	return uc.repo.UpdateMagnetTrapLog(ctx, item)
}

func (uc *qcUseCase) FinalizeMagnetTrapApproved(ctx context.Context, id uuid.UUID, actorName string, comments string) error {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now()
	resolvedActor := strings.TrimSpace(actorName)
	if resolvedActor == "" {
		resolvedActor = actor.DisplayNameFrom(ctx)
	}
	item.ApprovalStatus = "approved"
	if item.QCMonitoredAt == nil {
		if resolvedActor != "" {
			item.QCName = resolvedActor
		}
		item.QCMonitoredAt = &now
		if strings.TrimSpace(comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(comments)
		}
	} else {
		if resolvedActor != "" {
			item.QAVerifiedBy = resolvedActor
		}
		if item.QAVerifiedAt == nil {
			item.QAVerifiedAt = &now
		}
	}
	item.RejectionReason = ""
	item.MarkPosted(resolvedActor)
	return uc.repo.UpdateMagnetTrapLog(ctx, item)
}

func (uc *qcUseCase) FinalizeMagnetTrapRejected(ctx context.Context, id uuid.UUID, reason string, actorName string) error {
	item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
	if err != nil {
		return err
	}
	item.ApprovalStatus = "rejected"
	item.RejectionReason = strings.TrimSpace(reason)
	item.DocumentStatus = types.DocStatusDraft
	item.PostedAt = nil
	item.PostedBy = ""
	return uc.repo.UpdateMagnetTrapLog(ctx, item)
}

// ─────────────────────────────────────────────────────────────────────────────
// Mesh Bolt Monitoring (MNM — Form QC-010-MNM.01)
// ─────────────────────────────────────────────────────────────────────────────

func (uc *qcUseCase) CreateMeshBoltLog(ctx context.Context, dto CreateMeshBoltLogDTO) (*domain.MeshBoltMonitoringLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}

	room := dto.Room
	if room == "" {
		room = "Ayak Mentah"
	}

	formType := dto.FormType
	if formType == "" {
		lowerRoom := strings.ToLower(room)
		if strings.Contains(lowerRoom, "gula cair") || strings.Contains(lowerRoom, "tangki") {
			formType = "MNB"
		} else if strings.Contains(lowerRoom, "brontol") {
			formType = "MBB"
		} else {
			formType = "MNM"
		}
	}

	var docCode, revCode string
	if formType == "MNB" {
		docCode = "QC-044-MNB"
		revCode = "00"
	} else if formType == "MBB" {
		docCode = "QC-054-MBB"
		revCode = "00"
	} else {
		docCode = "QC-049-MNM"
		revCode = "01"
	}
	if dto.DocumentCode != "" && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(dto.DocumentCode)), "QC-011-") {
		docCode = strings.TrimSpace(dto.DocumentCode)
	}
	if strings.TrimSpace(dto.RevisionCode) != "" {
		revCode = strings.TrimSpace(dto.RevisionCode)
	}

	stageCategory := dto.StageCategory
	if stageCategory == "" {
		if formType == "MNB" {
			stageCategory = "gula_cair"
		} else if formType == "MBB" {
			stageCategory = "brontol"
		} else if strings.Contains(strings.ToLower(room), "matang") {
			stageCategory = "matang"
		} else {
			stageCategory = "mentah"
		}
	}

	machineNo := strings.TrimSpace(dto.MachineNo)
	if machineNo == "" {
		if formType == "MNB" {
			machineNo = "Tangki Gula Cair"
		} else if formType == "MBB" {
			machineNo = "Mesin Brontol 01"
		} else {
			return nil, apperrors.NewBadRequest("Nomor mesin wajib diisi")
		}
	}

	meshSize := strings.TrimSpace(dto.MeshSize)
	if meshSize == "" {
		if formType == "MNB" || formType == "MBB" {
			meshSize = "-"
		} else {
			return nil, apperrors.NewBadRequest("Ukuran mesh wajib diisi")
		}
	}

	dto.PICResponsible = strings.TrimSpace(dto.PICResponsible)
	dto.InitialPICName = strings.TrimSpace(dto.InitialPICName)
	if dto.PICResponsible == "" {
		dto.PICResponsible = dto.InitialPICName
	}
	if dto.InitialPICName == "" {
		dto.InitialPICName = dto.PICResponsible
	}
	if dto.PICResponsible == "" || dto.InitialPICName == "" {
		return nil, apperrors.NewBadRequest("Penanggung jawab dan nama PIC wajib diisi")
	}

	month := dto.CheckMonth
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}

	docNo, err := docseq.Next(ctx, uc.repo, formType, dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen "+formType)
	}

	initCount := dto.InitialBoltCount
	if initCount <= 0 {
		initCount = 16
	}
	finalCount := dto.FinalBoltCount
	if finalCount <= 0 {
		finalCount = initCount
	}

	initComplete := true
	if dto.InitialIsComplete != nil {
		initComplete = *dto.InitialIsComplete
	}
	initTight := true
	if dto.InitialIsTight != nil {
		initTight = *dto.InitialIsTight
	}
	finalComplete := true
	if dto.FinalIsComplete != nil {
		finalComplete = *dto.FinalIsComplete
	}
	finalTight := true
	if dto.FinalIsTight != nil {
		finalTight = *dto.FinalIsTight
	}

	countMatched := initCount == finalCount

	status := "passed"
	if !countMatched || !finalComplete {
		status = "hazard_alert" // Potensi bahaya kontaminasi fisik mur/baut hilang!
	}

	var qaAt *time.Time
	if dto.QAVerifiedBy != "" {
		now := time.Now()
		qaAt = &now
	}

	initCond := dto.InitialCondition
	if initCond == "" {
		initCond = "SS304 Utuh & Bebas Karat"
	}

	item := &domain.MeshBoltMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:      docCode,
		RevisionCode:      revCode,
		FairtradeStatus:   strings.TrimSpace(dto.FairtradeStatus),
		FormType:          formType,
		StageCategory:     stageCategory,
		CheckMonth:        month,
		CheckDate:         dto.CheckDate,
		Room:              room,
		MachineNo:         machineNo,
		MeshSize:          meshSize,
		PICResponsible:    dto.PICResponsible,
		ProductionOrderID: dto.ProductionOrderID,
		ProductionStepID:  dto.ProductionStepID,
		BatchNo:           dto.BatchNo,
		InitialBoltCount:  initCount,
		InitialIsComplete: initComplete,
		InitialIsTight:    initTight,
		InitialCondition:  initCond,
		InitialFindings:   dto.InitialFindings,
		InitialAction:     dto.InitialAction,
		InitialPICName:    dto.InitialPICName,
		InitialQCName:     dto.InitialQCName,
		FinalBoltCount:    finalCount,
		FinalIsComplete:   finalComplete,
		FinalIsTight:      finalTight,
		IsCountMatched:    countMatched,
		FinalFindings:     dto.FinalFindings,
		FinalAction:       dto.FinalAction,
		FinalPICName:      dto.FinalPICName,
		FinalQCName:       dto.FinalQCName,
		QAVerifiedBy:      dto.QAVerifiedBy,
		QAVerifiedAt:      qaAt,
		BoltLocationNotes: dto.BoltLocationNotes,
		OverallStatus:     status,
		Notes:             dto.Notes,
	}

	if err := uc.repo.CreateMeshBoltLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat kondisi mur & baut mesh ayakan")
	}

	if !item.IsCountMatched || item.OverallStatus == "hazard_alert" {
		defect := "Bahaya Fisik Baut Lepas: Jumlah baut awal dan akhir tidak cocok"
		if item.FinalFindings != "" {
			defect += "; " + item.FinalFindings
		}
		_, _ = uc.AutoCreateBrontolOnQCFailure(ctx, AutoBrontolTrigger{
			SourceStage:        domain.StageMeshBolt,
			SourceInspectionID: &item.ID,
			SourceInspectionNo: item.DocumentNo,
			ProductionOrderID:  item.ProductionOrderID,
			BatchNo:            item.BatchNo,
			ProductName:        "Gula Semut (Line " + item.Room + ")",
			MachineNo:          item.MachineNo,
			MeshSize:           item.MeshSize,
			MaterialType:       "BM",
			DefectReason:       defect,
			ActionDisposition:  domain.ActionHold,
			OperatorName:       item.FinalPICName,
			QCInspectorName:    item.FinalQCName,
			Notes:              item.Notes,
		})
	}

	return item, nil
}

func (uc *qcUseCase) GetMeshBoltLogByID(ctx context.Context, id uuid.UUID) (*domain.MeshBoltMonitoringLog, error) {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring mur & baut tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListMeshBoltLogs(ctx context.Context, month string, room string, machineNo string, formType string, stageCategory string) ([]domain.MeshBoltMonitoringLog, error) {
	list, err := uc.repo.ListMeshBoltLogs(ctx, month, room, machineNo, formType, stageCategory)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar monitoring mur & baut")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateMeshBoltLog(ctx context.Context, id uuid.UUID, dto UpdateMeshBoltLogDTO) (*domain.MeshBoltMonitoringLog, error) {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring mur & baut tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
	}
	if dto.DocumentCode != "" && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(dto.DocumentCode)), "QC-011-") {
		item.DocumentCode = dto.DocumentCode
	}
	if dto.RevisionCode != "" {
		item.RevisionCode = dto.RevisionCode
	}
	if dto.FairtradeStatus != "" {
		item.FairtradeStatus = dto.FairtradeStatus
	}
	if dto.BoltLocationNotes != "" {
		item.BoltLocationNotes = dto.BoltLocationNotes
	}
	if dto.FormType != "" {
		item.FormType = dto.FormType
	}
	if dto.StageCategory != "" {
		item.StageCategory = dto.StageCategory
	}
	if dto.Room != "" {
		item.Room = dto.Room
	}
	if dto.MachineNo != "" {
		item.MachineNo = dto.MachineNo
	}
	if dto.MeshSize != "" {
		item.MeshSize = dto.MeshSize
	}
	if dto.PICResponsible != "" {
		item.PICResponsible = dto.PICResponsible
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductionStepID != nil {
		item.ProductionStepID = dto.ProductionStepID
	}
	if dto.BatchNo != "" {
		item.BatchNo = dto.BatchNo
	}
	if dto.InitialBoltCount != nil {
		item.InitialBoltCount = *dto.InitialBoltCount
	}
	if dto.InitialIsComplete != nil {
		item.InitialIsComplete = *dto.InitialIsComplete
	}
	if dto.InitialIsTight != nil {
		item.InitialIsTight = *dto.InitialIsTight
	}
	if dto.InitialCondition != "" {
		item.InitialCondition = dto.InitialCondition
	}
	if dto.InitialFindings != "" {
		item.InitialFindings = dto.InitialFindings
	}
	if dto.InitialAction != "" {
		item.InitialAction = dto.InitialAction
	}
	if dto.InitialPICName != "" {
		item.InitialPICName = dto.InitialPICName
	}
	if dto.InitialQCName != "" {
		item.InitialQCName = dto.InitialQCName
	}
	if dto.FinalBoltCount != nil {
		item.FinalBoltCount = *dto.FinalBoltCount
	}
	if dto.FinalIsComplete != nil {
		item.FinalIsComplete = *dto.FinalIsComplete
	}
	if dto.FinalIsTight != nil {
		item.FinalIsTight = *dto.FinalIsTight
	}

	item.IsCountMatched = item.InitialBoltCount == item.FinalBoltCount

	if dto.FinalFindings != "" {
		item.FinalFindings = dto.FinalFindings
	}
	if dto.FinalAction != "" {
		item.FinalAction = dto.FinalAction
	}
	if dto.FinalPICName != "" {
		item.FinalPICName = dto.FinalPICName
	}
	if dto.FinalQCName != "" {
		item.FinalQCName = dto.FinalQCName
	}
	if dto.QAVerifiedBy != "" {
		item.QAVerifiedBy = dto.QAVerifiedBy
		now := time.Now()
		item.QAVerifiedAt = &now
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else if !item.IsCountMatched || !item.FinalIsComplete {
		item.OverallStatus = "hazard_alert"
	} else {
		item.OverallStatus = "passed"
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}

	if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan mur & baut")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteMeshBoltLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetMeshBoltLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteMeshBoltLog(ctx, id)
}

func (uc *qcUseCase) SubmitMeshBoltLog(ctx context.Context, id uuid.UUID) (*domain.MeshBoltMonitoringLog, error) {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring mur & baut (MNM) tidak ditemukan")
	}
	if item.ApprovalStatus == "approved" || item.IsPosted() {
		return nil, apperrors.NewConflict("Dokumen MNM sudah diverifikasi QA dan dikunci")
	}
	if item.ApprovalStatus == "pending_qc" || item.ApprovalStatus == "pending_approval" {
		return nil, apperrors.NewConflict("Dokumen MNM sudah diajukan dan menunggu monitoring QC")
	}

	actorName := actor.DisplayNameFrom(ctx)
	if actorName == "" {
		actorName = item.InitialPICName
	}
	actorEmail := actor.EmailFrom(ctx)
	now := time.Now()
	uid := actor.UserIDFrom(ctx)
	var requesterID *uuid.UUID
	if uid != uuid.Nil {
		requesterID = &uid
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		summary := fmt.Sprintf("%s • %s • %s • %s", item.CheckDate, item.FormType, item.Room, item.MachineNo)
		if res, subErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   MeshBoltLogDocumentType,
			DocumentID:     item.ID,
			DocumentNumber: item.DocumentNo,
			Summary:        summary,
			RequesterID:    requesterID,
			RequesterName:  actorName,
			RequesterEmail: actorEmail,
		}); subErr == nil && res != nil && res.RequiresApproval {
			requiresApproval = true
		} else if subErr != nil {
			return nil, subErr
		}
	}

	item.SubmittedBy = actorName
	item.SubmittedByEmail = actorEmail
	item.SubmittedAt = &now
	item.RejectionReason = ""
	if requiresApproval {
		item.ApprovalStatus = "pending_approval"
	} else {
		item.ApprovalStatus = "pending_qc"
	}
	if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengajukan dokumen MNM")
	}
	return item, nil
}

func (uc *qcUseCase) ApproveMeshBoltLog(ctx context.Context, id uuid.UUID, comments string) (*domain.MeshBoltMonitoringLog, error) {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring mur & baut (MNM) tidak ditemukan")
	}
	actorName := actor.DisplayNameFrom(ctx)
	now := time.Now()

	if item.ApprovalStatus == "pending_approval" && uc.approvalUC != nil {
		req, rErr := uc.approvalUC.GetActiveRequestForDocument(ctx, MeshBoltLogDocumentType, id)
		if rErr == nil && req != nil {
			if _, err := uc.approvalUC.ApproveStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: primaryActorRole(ctx),
				Comments:  strings.TrimSpace(comments),
			}); err != nil {
				return nil, err
			}
			return uc.repo.GetMeshBoltLogByID(ctx, id)
		}
	}

	switch item.ApprovalStatus {
	case "pending_qc", "pending_approval":
		item.QCMonitoredBy = actorName
		item.QCMonitoredAt = &now
		if item.InitialQCName == "" {
			item.InitialQCName = actorName
		}
		if item.FinalQCName == "" {
			item.FinalQCName = actorName
		}
		if strings.TrimSpace(comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(comments)
		}
		item.ApprovalStatus = "qc_monitored"
		item.RejectionReason = ""
	case "qc_monitored":
		item.QAVerifiedBy = actorName
		item.QAVerifiedAt = &now
		item.ApprovalStatus = "approved"
		item.RejectionReason = ""
		item.MarkPosted(actorName)
	default:
		return nil, apperrors.NewConflict("Dokumen MNM harus diajukan terlebih dahulu sebelum dimonitor/diverifikasi")
	}

	if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memproses approval MNM")
	}
	return item, nil
}

func (uc *qcUseCase) RejectMeshBoltLog(ctx context.Context, id uuid.UUID, reason string) (*domain.MeshBoltMonitoringLog, error) {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring mur & baut (MNM) tidak ditemukan")
	}
	actorName := actor.DisplayNameFrom(ctx)
	if item.ApprovalStatus == "pending_approval" && uc.approvalUC != nil {
		req, rErr := uc.approvalUC.GetActiveRequestForDocument(ctx, MeshBoltLogDocumentType, id)
		if rErr == nil && req != nil {
			if _, err := uc.approvalUC.RejectStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: primaryActorRole(ctx),
				Comments:  strings.TrimSpace(reason),
			}); err != nil {
				return nil, err
			}
			return uc.repo.GetMeshBoltLogByID(ctx, id)
		}
	}
	if item.ApprovalStatus == "approved" || item.IsPosted() {
		return nil, apperrors.NewConflict("Dokumen MNM sudah final dan tidak dapat ditolak")
	}
	item.ApprovalStatus = "rejected"
	item.RejectionReason = strings.TrimSpace(reason)
	item.DocumentStatus = types.DocStatusDraft
	item.PostedAt = nil
	item.PostedBy = ""
	if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menolak dokumen MNM")
	}
	return item, nil
}

func (uc *qcUseCase) OnMeshBoltStepApproved(ctx context.Context, id uuid.UUID, step approvalApp.StepResponseDTO) error {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return err
	}
	actedAt := time.Now()
	if step.ActedAt != nil {
		actedAt = *step.ActedAt
	}
	name := strings.TrimSpace(step.ActedByName)
	if item.QCMonitoredAt == nil {
		if name != "" {
			item.QCMonitoredBy = name
			if item.InitialQCName == "" {
				item.InitialQCName = name
			}
		}
		item.QCMonitoredAt = &actedAt
		if strings.TrimSpace(step.Comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(step.Comments)
		}
		item.ApprovalStatus = "qc_monitored"
	} else {
		if name != "" {
			item.QAVerifiedBy = name
		}
		item.QAVerifiedAt = &actedAt
	}
	return uc.repo.UpdateMeshBoltLog(ctx, item)
}

func (uc *qcUseCase) FinalizeMeshBoltApproved(ctx context.Context, id uuid.UUID, actorName string, comments string) error {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now()
	resolved := strings.TrimSpace(actorName)
	if resolved == "" {
		resolved = actor.DisplayNameFrom(ctx)
	}
	if item.QCMonitoredAt == nil {
		item.QCMonitoredBy = resolved
		item.QCMonitoredAt = &now
		if strings.TrimSpace(comments) != "" {
			item.QCMonitoringNotes = strings.TrimSpace(comments)
		}
	} else {
		item.QAVerifiedBy = resolved
		item.QAVerifiedAt = &now
	}
	item.ApprovalStatus = "approved"
	item.RejectionReason = ""
	item.MarkPosted(resolved)
	return uc.repo.UpdateMeshBoltLog(ctx, item)
}

func (uc *qcUseCase) FinalizeMeshBoltRejected(ctx context.Context, id uuid.UUID, reason string, actorName string) error {
	item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
	if err != nil {
		return err
	}
	item.ApprovalStatus = "rejected"
	item.RejectionReason = strings.TrimSpace(reason)
	item.DocumentStatus = types.DocStatusDraft
	item.PostedAt = nil
	item.PostedBy = ""
	return uc.repo.UpdateMeshBoltLog(ctx, item)
}

// ─────────────────────────────────────────────────────────────────────────────
// Oven Monitoring (MNO — Form QC-012-MNO.05)
// ─────────────────────────────────────────────────────────────────────────────

const ovenTargetMoistureMax = 1.5

func isOvenTargetMoistureReached(moisture float64) bool {
	return moisture <= ovenTargetMoistureMax && moisture > 0
}

// resolveNonPlaceholderName returns raw when it is non-empty and not equal to
// placeholder (case-insensitive), otherwise returning the first non-placeholder fallback.
func resolveNonPlaceholderName(raw string, placeholder string, fallbacks ...string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed != "" && !strings.EqualFold(trimmed, placeholder) {
		return trimmed
	}
	for _, fb := range fallbacks {
		if v := strings.TrimSpace(fb); v != "" && !strings.EqualFold(v, placeholder) {
			return v
		}
	}
	return ""
}

func (uc *qcUseCase) CreateOvenLog(ctx context.Context, dto CreateOvenLogDTO) (*domain.OvenMonitoringLog, error) {
	if strings.TrimSpace(dto.OvenNo) == "" {
		return nil, apperrors.NewBadRequest("Nomor oven wajib diisi")
	}
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	if strings.TrimSpace(dto.BatchNo) == "" {
		return nil, apperrors.NewBadRequest("Nomor batch wajib diisi")
	}
	if strings.TrimSpace(dto.ProductName) == "" {
		return nil, apperrors.NewBadRequest("Nama produk wajib diisi")
	}
	if strings.TrimSpace(dto.InitialTime) == "" || strings.TrimSpace(dto.StabilizedTime) == "" || strings.TrimSpace(dto.FinalTime) == "" {
		return nil, apperrors.NewBadRequest("Jam masuk, stabil, dan jam keluar oven wajib diisi")
	}

	picName := resolveNonPlaceholderName(dto.PICName, "Operator Oven", actor.DisplayNameFrom(ctx))
	if picName == "" {
		return nil, apperrors.NewBadRequest("Nama operator/PIC wajib diisi")
	}

	qcVerifierName := resolveNonPlaceholderName(dto.QCVerifierName, "Staff QC")

	month := dto.CheckMonth
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}

	docNo, err := docseq.Next(ctx, uc.repo, "MNO", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen MNO")
	}

	// Target Moisture Content <= 1.5%
	targetReached := isOvenTargetMoistureReached(dto.FinalMoisture)

	status := "passed"
	if !targetReached {
		status = "re_oven" // Kadar air masih melebihi toleransi maksimal 1.5%!
	}

	qcPassed := targetReached
	if dto.QCPassed != nil {
		qcPassed = *dto.QCPassed
	}

	revCode := strings.TrimSpace(dto.RevisionCode)
	if revCode == "" {
		revCode = "05"
	}
	ftStatus := strings.TrimSpace(dto.FairtradeStatus)
	if ftStatus == "" {
		ftStatus = "FAIRTRADE"
	}

	item := &domain.OvenMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		RevisionCode:            revCode,
		FairtradeStatus:         ftStatus,
		Certifications:          dto.Certifications,
		CheckMonth:              month,
		CheckDate:               dto.CheckDate,
		OvenNo:                  dto.OvenNo,
		ProductionOrderID:       dto.ProductionOrderID,
		ProductionStepID:        dto.ProductionStepID,
		BatchNo:                 dto.BatchNo,
		ProductName:             dto.ProductName,
		InitialTemperature:      dto.InitialTemperature,
		InitialTime:             dto.InitialTime,
		InitialMoisture:         dto.InitialMoisture,
		StabilizedTime:          dto.StabilizedTime,
		ProcessTemperature:      dto.ProcessTemperature,
		ProcessMoisture1:        dto.ProcessMoisture1,
		ProcessMoisture2:        dto.ProcessMoisture2,
		ProcessMoisture3:        dto.ProcessMoisture3,
		ProcessMoisture4:        dto.ProcessMoisture4,
		FinalTemperature:        dto.FinalTemperature,
		FinalTime:               dto.FinalTime,
		FinalMoisture:           dto.FinalMoisture,
		IsTargetMoistureReached: targetReached,
		Issues:                  dto.Issues,
		ActionTaken:             dto.ActionTaken,
		PICName:                 picName,
		QCVerifierName:          qcVerifierName,
		QCPassed:                qcPassed,
		OverallStatus:           status,
		Notes:                   dto.Notes,
	}

	if err := uc.repo.CreateOvenLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat monitoring oven")
	}

	if !item.QCPassed || !item.IsTargetMoistureReached || item.OverallStatus == "failed" || item.OverallStatus == "re_oven" {
		defect := fmt.Sprintf("Kadar air oven %.2f%% (target <= %.1f%%)", item.FinalMoisture, ovenTargetMoistureMax)
		if item.Issues != "" {
			defect += "; " + item.Issues
		}
		_, _ = uc.AutoCreateBrontolOnQCFailure(ctx, AutoBrontolTrigger{
			SourceStage:        domain.StageOven,
			SourceInspectionID: &item.ID,
			SourceInspectionNo: item.DocumentNo,
			ProductionOrderID:  item.ProductionOrderID,
			ProductName:        item.ProductName,
			BatchNo:            item.BatchNo,
			MachineNo:          item.OvenNo,
			MaterialType:       "BO",
			DefectReason:       defect,
			ActionDisposition:  domain.ActionReOven,
			OperatorName:       item.PICName,
			QCInspectorName:    item.QCVerifierName,
			Notes:              item.Notes,
		})
	}

	return item, nil
}

func (uc *qcUseCase) GetOvenLogByID(ctx context.Context, id uuid.UUID) (*domain.OvenMonitoringLog, error) {
	item, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring oven tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListOvenLogs(ctx context.Context, month string, ovenNo string, batchNo string) ([]domain.OvenMonitoringLog, error) {
	list, err := uc.repo.ListOvenLogs(ctx, month, ovenNo, batchNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar monitoring oven")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateOvenLog(ctx context.Context, id uuid.UUID, dto UpdateOvenLogDTO) (*domain.OvenMonitoringLog, error) {
	item, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring oven tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.RevisionCode != "" {
		item.RevisionCode = dto.RevisionCode
	}
	if dto.FairtradeStatus != "" {
		item.FairtradeStatus = dto.FairtradeStatus
	}
	if dto.Certifications != "" {
		item.Certifications = dto.Certifications
	}
	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
	}
	if dto.OvenNo != "" {
		item.OvenNo = dto.OvenNo
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductionStepID != nil {
		item.ProductionStepID = dto.ProductionStepID
	}
	if dto.BatchNo != "" {
		item.BatchNo = dto.BatchNo
	}
	if dto.ProductName != "" {
		item.ProductName = dto.ProductName
	}
	if dto.InitialTemperature != nil {
		item.InitialTemperature = *dto.InitialTemperature
	}
	if dto.InitialTime != "" {
		item.InitialTime = dto.InitialTime
	}
	if dto.InitialMoisture != nil {
		item.InitialMoisture = *dto.InitialMoisture
	}
	if dto.StabilizedTime != "" {
		item.StabilizedTime = dto.StabilizedTime
	}
	if dto.ProcessTemperature != nil {
		item.ProcessTemperature = *dto.ProcessTemperature
	}
	if dto.ProcessMoisture1 != nil {
		item.ProcessMoisture1 = dto.ProcessMoisture1
	}
	if dto.ProcessMoisture2 != nil {
		item.ProcessMoisture2 = dto.ProcessMoisture2
	}
	if dto.ProcessMoisture3 != nil {
		item.ProcessMoisture3 = dto.ProcessMoisture3
	}
	if dto.ProcessMoisture4 != nil {
		item.ProcessMoisture4 = dto.ProcessMoisture4
	}
	if dto.FinalTemperature != nil {
		item.FinalTemperature = *dto.FinalTemperature
	}
	if dto.FinalTime != "" {
		item.FinalTime = dto.FinalTime
	}
	if dto.FinalMoisture != nil {
		item.FinalMoisture = *dto.FinalMoisture
		item.IsTargetMoistureReached = isOvenTargetMoistureReached(item.FinalMoisture)
		if !item.IsTargetMoistureReached {
			item.OverallStatus = "re_oven"
		} else {
			item.OverallStatus = "passed"
		}
		if dto.QCPassed == nil {
			item.QCPassed = item.IsTargetMoistureReached
		}
	}
	if dto.Issues != "" {
		item.Issues = dto.Issues
	}
	if dto.ActionTaken != "" {
		item.ActionTaken = dto.ActionTaken
	}
	if dto.PICName != "" || strings.EqualFold(strings.TrimSpace(item.PICName), "Operator Oven") {
		candidate := dto.PICName
		if candidate == "" {
			candidate = item.PICName
		}
		if resolved := resolveNonPlaceholderName(candidate, "Operator Oven", item.CreatedBy, actor.DisplayNameFrom(ctx)); resolved != "" {
			item.PICName = resolved
		}
	}
	if dto.QCVerifierName != "" {
		item.QCVerifierName = resolveNonPlaceholderName(dto.QCVerifierName, "Staff QC")
	} else if strings.EqualFold(strings.TrimSpace(item.QCVerifierName), "Staff QC") {
		item.QCVerifierName = ""
	}
	if dto.QCPassed != nil {
		item.QCPassed = *dto.QCPassed
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}

	if err := uc.repo.UpdateOvenLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan monitoring oven")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteOvenLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetOvenLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteOvenLog(ctx, id)
}

// ─────────────────────────────────────────────────────────────────────────────
// Filter Mesh Monitoring (MNP - Gula Cair & MMV - VCO — Form QC-045-MNP / QC-045-MMV)
// ─────────────────────────────────────────────────────────────────────────────

// isVCOMeshDTO reports whether a filter-mesh payload belongs to the VCO (MMV) form.
func isVCOMeshDTO(dto CreateFilterMeshLogDTO) bool {
	return strings.EqualFold(dto.Category, "vco") ||
		strings.EqualFold(strings.TrimSpace(dto.FormType), "MMV") ||
		strings.Contains(strings.ToUpper(dto.DocumentCode), "MMV")
}

// meshConditionOK reports whether a mesh condition text describes a good screen.
// Forms send free text such as "Baik" or "Utuh & Bersih Bebas Karat", so match on
// problem keywords instead of requiring the exact word "Baik".
func meshConditionOK(cond string) bool {
	c := strings.ToLower(strings.TrimSpace(cond))
	if c == "" {
		return true
	}
	c = strings.ReplaceAll(c, "bebas karat", "")
	c = strings.ReplaceAll(c, "tanpa karat", "")
	for _, bad := range []string{"rusak", "robek", "sobek", "putus", "bolong", "berlubang", "lubang", "kotor", "karat", "tidak", "aus", "gompal", "retak", "bengkok"} {
		if strings.Contains(c, bad) {
			return false
		}
	}
	return true
}

func (uc *qcUseCase) CreateFilterMeshLog(ctx context.Context, dto CreateFilterMeshLogDTO) (*domain.FilterMeshMonitoringLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	isVCO := isVCOMeshDTO(dto)
	if isVCO {
		dto.Category = "vco"
	}
	if !isVCO && strings.TrimSpace(dto.ProductName) == "" {
		return nil, apperrors.NewBadRequest("Nama produk wajib diisi")
	}
	if strings.TrimSpace(dto.MeshSize) == "" {
		return nil, apperrors.NewBadRequest("Ukuran mesh wajib diisi")
	}
	dto.PICResponsible = strings.TrimSpace(dto.PICResponsible)
	dto.InitialPICName = strings.TrimSpace(dto.InitialPICName)
	if dto.PICResponsible == "" {
		dto.PICResponsible = dto.InitialPICName
	}
	if dto.InitialPICName == "" {
		dto.InitialPICName = dto.PICResponsible
	}
	if dto.PICResponsible == "" || dto.InitialPICName == "" {
		return nil, apperrors.NewBadRequest("Penanggung jawab dan nama PIC wajib diisi")
	}

	month := dto.CheckMonth
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}

	category := dto.Category
	if category == "" {
		category = "gula_cair"
	}

	location := dto.Location
	if location == "" {
		if category == "vco" {
			location = "Ruang VCO"
		} else {
			location = "Ruang Gula Cair"
		}
	}

	docCode := strings.TrimSpace(dto.DocumentCode)
	if docCode == "" || strings.HasPrefix(strings.ToUpper(docCode), "QC-011-") {
		if category == "vco" {
			docCode = "QC-045-MMV"
		} else {
			docCode = "QC-045-MNP"
		}
	}
	revCode := strings.TrimSpace(dto.RevisionCode)
	if revCode == "" {
		revCode = "00"
	}

	seqPrefix := "MNP"
	if category == "vco" {
		seqPrefix = "MMV"
	}

	docNo, err := docseq.Next(ctx, uc.repo, seqPrefix, dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen "+seqPrefix)
	}

	initCond := dto.InitialCondition
	if initCond == "" {
		initCond = "Baik"
	}
	finalCond := dto.FinalCondition
	if finalCond == "" {
		finalCond = "Baik"
	}

	status := dto.OverallStatus
	if status == "" {
		if !meshConditionOK(initCond) || !meshConditionOK(finalCond) ||
			strings.TrimSpace(dto.InitialFindings) != "" || strings.TrimSpace(dto.FinalFindings) != "" {
			status = "action_required"
		} else {
			status = "passed"
		}
	}

	item := &domain.FilterMeshMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:     docCode,
		RevisionCode:     revCode,
		FairtradeStatus:  strings.TrimSpace(dto.FairtradeStatus),
		Category:         category,
		Location:         location,
		CheckMonth:       month,
		CheckDate:        dto.CheckDate,
		DayOfWeek:        dto.DayOfWeek,
		ProductName:      dto.ProductName,
		ProductCode:      dto.ProductCode,
		BatchNo:          strings.TrimSpace(dto.BatchNo),
		MeshSize:         dto.MeshSize,
		PICResponsible:   dto.PICResponsible,
		MachineNo:        strings.TrimSpace(dto.MachineNo),
		QAVerifiedBy:     strings.TrimSpace(dto.QAVerifiedBy),
		InitialCondition: initCond,
		InitialFindings:  dto.InitialFindings,
		InitialAction:    dto.InitialAction,
		InitialPICName:   dto.InitialPICName,
		InitialQCName:    dto.InitialQCName,
		FinalCondition:   finalCond,
		FinalFindings:    dto.FinalFindings,
		FinalAction:      dto.FinalAction,
		FinalPICName:     dto.FinalPICName,
		FinalQCName:      dto.FinalQCName,
		OverallStatus:    status,
		Notes:            dto.Notes,
	}

	if err := uc.repo.CreateFilterMeshLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat monitoring proses penyaringan")
	}

	return item, nil
}

func (uc *qcUseCase) GetFilterMeshLogByID(ctx context.Context, id uuid.UUID) (*domain.FilterMeshMonitoringLog, error) {
	item, err := uc.repo.GetFilterMeshLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses penyaringan tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListFilterMeshLogs(ctx context.Context, month string, category string, location string) ([]domain.FilterMeshMonitoringLog, error) {
	list, err := uc.repo.ListFilterMeshLogs(ctx, month, category, location)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar monitoring proses penyaringan")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateFilterMeshLog(ctx context.Context, id uuid.UUID, dto UpdateFilterMeshLogDTO) (*domain.FilterMeshMonitoringLog, error) {
	item, err := uc.repo.GetFilterMeshLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring proses penyaringan tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.DocumentCode != "" && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(dto.DocumentCode)), "QC-011-") {
		item.DocumentCode = strings.TrimSpace(dto.DocumentCode)
	}
	if dto.RevisionCode != "" {
		item.RevisionCode = strings.TrimSpace(dto.RevisionCode)
	}
	if dto.FairtradeStatus != "" {
		item.FairtradeStatus = strings.TrimSpace(dto.FairtradeStatus)
	}
	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
	}
	if dto.DayOfWeek != "" {
		item.DayOfWeek = dto.DayOfWeek
	}
	if dto.MachineNo != nil {
		item.MachineNo = strings.TrimSpace(*dto.MachineNo)
	}
	if dto.QAVerifiedBy != nil {
		item.QAVerifiedBy = strings.TrimSpace(*dto.QAVerifiedBy)
	}
	if dto.Category != "" {
		item.Category = dto.Category
	}
	if dto.Location != "" {
		item.Location = dto.Location
	}
	if dto.ProductName != "" {
		item.ProductName = dto.ProductName
	}
	if dto.ProductCode != "" {
		item.ProductCode = dto.ProductCode
	}
	if dto.BatchNo != "" {
		item.BatchNo = strings.TrimSpace(dto.BatchNo)
	}
	if dto.MeshSize != "" {
		item.MeshSize = dto.MeshSize
	}
	if dto.PICResponsible != "" {
		item.PICResponsible = dto.PICResponsible
	}
	if dto.InitialCondition != "" {
		item.InitialCondition = dto.InitialCondition
	}
	if dto.InitialFindings != "" {
		item.InitialFindings = dto.InitialFindings
	}
	if dto.InitialAction != "" {
		item.InitialAction = dto.InitialAction
	}
	if dto.InitialPICName != "" {
		item.InitialPICName = dto.InitialPICName
	}
	if dto.InitialQCName != "" {
		item.InitialQCName = dto.InitialQCName
	}
	if dto.FinalCondition != "" {
		item.FinalCondition = dto.FinalCondition
	}
	if dto.FinalFindings != "" {
		item.FinalFindings = dto.FinalFindings
	}
	if dto.FinalAction != "" {
		item.FinalAction = dto.FinalAction
	}
	if dto.FinalPICName != "" {
		item.FinalPICName = dto.FinalPICName
	}
	if dto.FinalQCName != "" {
		item.FinalQCName = dto.FinalQCName
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}

	if err := uc.repo.UpdateFilterMeshLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan monitoring proses penyaringan")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteFilterMeshLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetFilterMeshLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteFilterMeshLog(ctx, id)
}

// ─────────────────────────────────────────────────────────────────────────────
// Brontol Blade Monitoring (MPB — Form QC-055-MPB)
// ─────────────────────────────────────────────────────────────────────────────

func (uc *qcUseCase) CreateBrontolBladeLog(ctx context.Context, dto CreateBrontolBladeLogDTO) (*domain.BrontolBladeMonitoringLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	if strings.TrimSpace(dto.ProductName) == "" {
		return nil, apperrors.NewBadRequest("Nama produk wajib diisi")
	}
	dto.PICResponsible = strings.TrimSpace(dto.PICResponsible)
	dto.InitialPICName = strings.TrimSpace(dto.InitialPICName)
	if dto.PICResponsible == "" {
		dto.PICResponsible = dto.InitialPICName
	}
	if dto.InitialPICName == "" {
		dto.InitialPICName = dto.PICResponsible
	}
	if dto.PICResponsible == "" || dto.InitialPICName == "" {
		return nil, apperrors.NewBadRequest("Penanggung jawab dan nama PIC wajib diisi")
	}

	month := dto.CheckMonth
	if month == "" && len(dto.CheckDate) >= 7 {
		month = dto.CheckDate[:7]
	}

	location := dto.Location
	if location == "" {
		location = "Ruang ayak matang"
	}

	docCode := strings.TrimSpace(dto.DocumentCode)
	if docCode == "" || strings.HasPrefix(strings.ToUpper(docCode), "QC-011-") {
		docCode = "QC-055-MPB"
	}
	revCode := strings.TrimSpace(dto.RevisionCode)
	if revCode == "" {
		revCode = "00"
	}

	docNo, err := docseq.Next(ctx, uc.repo, "MPB", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen MPB")
	}

	initCond := dto.InitialCondition
	if initCond == "" {
		initCond = "Baik"
	}
	finalCond := dto.FinalCondition
	if finalCond == "" {
		finalCond = "Baik"
	}

	status := dto.OverallStatus
	if status == "" {
		if initCond == "Gompal" || initCond == "Retak" || finalCond == "Gompal" || finalCond == "Retak" {
			status = "hazard_alert"
		} else if initCond != "Baik" || finalCond != "Baik" || dto.InitialFindings != "" || dto.FinalFindings != "" {
			status = "action_required"
		} else {
			status = "passed"
		}
	}

	item := &domain.BrontolBladeMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:     docCode,
		RevisionCode:     revCode,
		FairtradeStatus:  strings.TrimSpace(dto.FairtradeStatus),
		CheckMonth:       month,
		CheckDate:        dto.CheckDate,
		DayOfWeek:        dto.DayOfWeek,
		Location:         location,
		PICResponsible:   dto.PICResponsible,
		ProductName:      dto.ProductName,
		ProductCode:      dto.ProductCode,
		InitialCondition: initCond,
		InitialFindings:  dto.InitialFindings,
		InitialAction:    dto.InitialAction,
		InitialPICName:   dto.InitialPICName,
		InitialQCName:    dto.InitialQCName,
		FinalCondition:   finalCond,
		FinalFindings:    dto.FinalFindings,
		FinalAction:      dto.FinalAction,
		FinalPICName:     dto.FinalPICName,
		FinalQCName:      dto.FinalQCName,
		OverallStatus:    status,
		Notes:            dto.Notes,
	}

	if err := uc.repo.CreateBrontolBladeLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat monitoring bilah pisau mesin brontol")
	}

	if item.OverallStatus == "hazard_alert" {
		defect := "Bahaya Bilah Pisau Brontol Rusak/Gompal: " + item.InitialCondition
		if item.FinalCondition != "Baik" {
			defect += " / Akhir: " + item.FinalCondition
		}
		if item.FinalFindings != "" {
			defect += "; " + item.FinalFindings
		}
		_, _ = uc.AutoCreateBrontolOnQCFailure(ctx, AutoBrontolTrigger{
			SourceStage:        domain.StageBrontol,
			SourceInspectionID: &item.ID,
			SourceInspectionNo: item.DocumentNo,
			ProductName:        item.ProductName,
			MaterialType:       "BM",
			DefectReason:       defect,
			ActionDisposition:  domain.ActionHold,
			OperatorName:       item.FinalPICName,
			QCInspectorName:    item.FinalQCName,
			Notes:              item.Notes,
		})
	}

	return item, nil
}

func (uc *qcUseCase) GetBrontolBladeLogByID(ctx context.Context, id uuid.UUID) (*domain.BrontolBladeMonitoringLog, error) {
	item, err := uc.repo.GetBrontolBladeLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring bilah pisau tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListBrontolBladeLogs(ctx context.Context, month string, productCode string) ([]domain.BrontolBladeMonitoringLog, error) {
	list, err := uc.repo.ListBrontolBladeLogs(ctx, month, productCode)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar monitoring bilah pisau")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateBrontolBladeLog(ctx context.Context, id uuid.UUID, dto UpdateBrontolBladeLogDTO) (*domain.BrontolBladeMonitoringLog, error) {
	item, err := uc.repo.GetBrontolBladeLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring bilah pisau tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.DocumentCode != "" && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(dto.DocumentCode)), "QC-011-") {
		item.DocumentCode = strings.TrimSpace(dto.DocumentCode)
	}
	if dto.RevisionCode != "" {
		item.RevisionCode = strings.TrimSpace(dto.RevisionCode)
	}
	if dto.FairtradeStatus != "" {
		item.FairtradeStatus = strings.TrimSpace(dto.FairtradeStatus)
	}
	if dto.CheckMonth != "" {
		item.CheckMonth = dto.CheckMonth
	}
	if dto.CheckDate != "" {
		item.CheckDate = dto.CheckDate
	}
	if dto.DayOfWeek != "" {
		item.DayOfWeek = dto.DayOfWeek
	}
	if dto.Location != "" {
		item.Location = dto.Location
	}
	if dto.PICResponsible != "" {
		item.PICResponsible = dto.PICResponsible
	}
	if dto.ProductName != "" {
		item.ProductName = dto.ProductName
	}
	if dto.ProductCode != "" {
		item.ProductCode = dto.ProductCode
	}
	if dto.InitialCondition != "" {
		item.InitialCondition = dto.InitialCondition
	}
	if dto.InitialFindings != "" {
		item.InitialFindings = dto.InitialFindings
	}
	if dto.InitialAction != "" {
		item.InitialAction = dto.InitialAction
	}
	if dto.InitialPICName != "" {
		item.InitialPICName = dto.InitialPICName
	}
	if dto.InitialQCName != "" {
		item.InitialQCName = dto.InitialQCName
	}
	if dto.FinalCondition != "" {
		item.FinalCondition = dto.FinalCondition
	}
	if dto.FinalFindings != "" {
		item.FinalFindings = dto.FinalFindings
	}
	if dto.FinalAction != "" {
		item.FinalAction = dto.FinalAction
	}
	if dto.FinalPICName != "" {
		item.FinalPICName = dto.FinalPICName
	}
	if dto.FinalQCName != "" {
		item.FinalQCName = dto.FinalQCName
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else {
		if item.InitialCondition == "Gompal" || item.InitialCondition == "Retak" || item.FinalCondition == "Gompal" || item.FinalCondition == "Retak" {
			item.OverallStatus = "hazard_alert"
		} else if item.InitialCondition != "Baik" || item.FinalCondition != "Baik" || item.InitialFindings != "" || item.FinalFindings != "" {
			item.OverallStatus = "action_required"
		} else {
			item.OverallStatus = "passed"
		}
	}
	if dto.Notes != "" {
		item.Notes = dto.Notes
	}

	if err := uc.repo.UpdateBrontolBladeLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan monitoring bilah pisau")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteBrontolBladeLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetBrontolBladeLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteBrontolBladeLog(ctx, id)
}
