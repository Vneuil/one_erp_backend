package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

const AssetReassessmentDocumentType = "asset_reassessment"

var validResidualBases = map[string]bool{
	domain.ResidualBasisEstimatedResale:     true,
	domain.ResidualBasisHistoricalData:      true,
	domain.ResidualBasisMarketValue:         true,
	domain.ResidualBasisTechnicalEstimation: true,
	domain.ResidualBasisZeroValue:           true,
}

var validFrequencies = map[string]bool{
	domain.FrequencyMonthly:   true,
	domain.FrequencyQuarterly: true,
	domain.FrequencyAnnually:  true,
}

func marshalSnapshot(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func writeAssetAuditLog(
	ctx context.Context,
	repo domain.AssetsRepository,
	assetID uuid.UUID,
	bookType string,
	action string,
	refID *uuid.UUID,
	effectiveDate string,
	reason string,
	beforeObj any,
	afterObj any,
) {
	var actorID *uuid.UUID
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		actorID = &uid
	}
	actorName := actor.DisplayNameFrom(ctx)
	if actorName == "" {
		actorName = "System"
	}
	entry := &domain.AssetAuditLog{
		AssetID:        assetID,
		BookType:       bookType,
		Action:         action,
		ReferenceID:    refID,
		ActorID:        actorID,
		ActorName:      actorName,
		ActorEmail:     actor.EmailFrom(ctx),
		EffectiveDate:  effectiveDate,
		Reason:         reason,
		BeforeSnapshot: marshalSnapshot(beforeObj),
		AfterSnapshot:  marshalSnapshot(afterObj),
	}
	_ = repo.CreateAuditLog(ctx, entry)
}

func (uc *assetsUseCase) prepareReassessment(
	ctx context.Context,
	assetID uuid.UUID,
	dto CreateReassessmentDTO,
	requireChangeAndReason bool,
) (*domain.FixedAsset, *domain.AssetDepreciationBook, ReassessmentSimulationDTO, string, int, string, error) {
	bt, err := normalizeBookType(dto.BookType)
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", err
	}
	a, err := uc.repo.GetAssetByID(ctx, assetID)
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewNotFound("Asset not found")
	}
	if a.Status == "Disposed" {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Cannot reassess a disposed asset")
	}

	book, err := uc.repo.GetBook(ctx, assetID, bt)
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewInternal(err, "Failed to load depreciation book")
	}
	if book == nil {
		if bt == domain.BookTypeFiscal {
			return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Fiscal book is not configured for this asset")
		}
		synthesized := effectiveBookForAsset(*a, nil)
		book = &synthesized
	}

	effDate := strings.TrimSpace(dto.EffectiveDate)
	if effDate == "" {
		effDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", effDate); err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("effectiveDate must be in YYYY-MM-DD format")
	}
	if effDate < book.DepreciationStartDate {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Effective date cannot be earlier than depreciation start date (" + book.DepreciationStartDate + ")")
	}

	postings, err := uc.repo.ListDepreciationPostingsByBook(ctx, &assetID, bt, "")
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewInternal(err, "Failed to load depreciation postings")
	}
	effMonth := effDate[:7]
	if len(postings) > 0 {
		lastPeriod := postings[len(postings)-1].Period
		if effMonth <= lastPeriod {
			return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest(
				fmt.Sprintf("Effective date month (%s) must be after the last posted depreciation period (%s) to preserve historical postings", effMonth, lastPeriod),
			)
		}
	}

	newResidual := book.ResidualValue
	if dto.NewResidualValue != nil {
		newResidual = round2(*dto.NewResidualValue)
	}
	if newResidual < 0 {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("New residual value cannot be negative")
	}
	if a.PurchasePrice > 0 && newResidual >= a.PurchasePrice {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("New residual value must be less than acquisition cost")
	}

	newBasis := strings.TrimSpace(dto.NewResidualValueBasis)
	if newBasis == "" {
		if newResidual == 0 {
			newBasis = domain.ResidualBasisZeroValue
		} else if book.ResidualValueBasis != "" && book.ResidualValueBasis != domain.ResidualBasisZeroValue {
			newBasis = book.ResidualValueBasis
		} else {
			newBasis = domain.ResidualBasisEstimatedResale
		}
	}
	if !validResidualBases[newBasis] {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Invalid residualValueBasis")
	}

	newLifeMonths := book.UsefulLifeMonths
	if dto.NewUsefulLifeMonths != nil && *dto.NewUsefulLifeMonths > 0 {
		newLifeMonths = *dto.NewUsefulLifeMonths
	} else if dto.NewUsefulLifeYears != nil && *dto.NewUsefulLifeYears > 0 {
		newLifeMonths = *dto.NewUsefulLifeYears * 12
	}
	if newLifeMonths <= 0 {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("New useful life must be positive")
	}

	newFreq := strings.TrimSpace(dto.NewDepreciationFrequency)
	if newFreq == "" {
		newFreq = book.DepreciationFrequency
	}
	if !validFrequencies[newFreq] {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("depreciationFrequency must be monthly, quarterly, or annually")
	}

	if requireChangeAndReason {
		if len(strings.TrimSpace(dto.Reason)) < 10 {
			return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Alasan penilaian ulang (reason) minimal 10 karakter")
		}
		changed := newResidual != book.ResidualValue ||
			newLifeMonths != book.UsefulLifeMonths ||
			newFreq != book.DepreciationFrequency ||
			newBasis != book.ResidualValueBasis
		if !changed {
			return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest("Minimal satu parameter penyusutan (nilai residu, umur ekonomis, frekuensi, atau pendekatan) harus berubah")
		}
	}

	approvedReass, err := uc.repo.ListApprovedReassessments(ctx, &assetID, bt)
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewInternal(err, "Failed to load approved reassessments")
	}

	sim, err := SimulateReassessmentMath(*a, *book, postings, approvedReass, effDate, newResidual, newLifeMonths, newFreq)
	if err != nil {
		return nil, nil, ReassessmentSimulationDTO{}, "", 0, "", apperrors.NewBadRequest(err.Error())
	}
	return a, book, sim, newBasis, newLifeMonths, newFreq, nil
}

func (uc *assetsUseCase) SimulateReassessment(ctx context.Context, assetID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentSimulationDTO, error) {
	_, _, sim, _, _, _, err := uc.prepareReassessment(ctx, assetID, dto, false)
	if err != nil {
		return nil, err
	}
	return &sim, nil
}

func (uc *assetsUseCase) CreateReassessment(ctx context.Context, assetID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentResponseDTO, error) {
	a, book, sim, newBasis, newLifeMonths, newFreq, err := uc.prepareReassessment(ctx, assetID, dto, true)
	if err != nil {
		return nil, err
	}

	// Ensure book exists in DB (for legacy assets that didn't have a book row yet).
	if book.ID == uuid.Nil {
		book.TenantID = a.TenantID
		if err := uc.repo.CreateBook(ctx, book); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to persist commercial depreciation book")
		}
	}

	existing, err := uc.repo.ListReassessments(ctx, &assetID, book.BookType, "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing reassessments")
	}
	for _, ex := range existing {
		if ex.Status == domain.ReassessmentStatusDraft || ex.Status == domain.ReassessmentStatusRevised || ex.Status == domain.ReassessmentStatusPendingApproval {
			return nil, apperrors.NewConflict("Masih ada pengajuan reassessment yang berstatus draft, revised, atau menunggu approval untuk buku ini (" + ex.ReassessmentNumber + ")")
		}
	}

	now := time.Now()
	var reqID *uuid.UUID
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		reqID = &uid
	}
	reqName := actor.DisplayNameFrom(ctx)
	if reqName == "" {
		reqName = "System"
	}

	re := &domain.AssetReassessment{
		TenantID:                 a.TenantID,
		ReassessmentNumber:       "RAS-" + now.Format("200601") + "-" + strings.ToUpper(uuid.New().String()[:6]),
		AssetID:                  a.ID,
		BookType:                 book.BookType,
		EffectiveDate:            sim.EffectiveDate,
		OldResidualValue:         book.ResidualValue,
		NewResidualValue:         sim.NewResidualValue,
		OldResidualValueBasis:    book.ResidualValueBasis,
		NewResidualValueBasis:    newBasis,
		OldUsefulLifeMonths:      book.UsefulLifeMonths,
		NewUsefulLifeMonths:      newLifeMonths,
		OldDepreciationMethod:    book.DepreciationMethod,
		NewDepreciationMethod:    book.DepreciationMethod,
		OldDepreciationFrequency: book.DepreciationFrequency,
		NewDepreciationFrequency: newFreq,
		AccumulatedBefore:        sim.AccumulatedBefore,
		NBVAtEffectiveDate:       sim.NBVAtEffectiveDate,
		OldPeriodicDepreciation:  sim.OldPeriodicDepreciation,
		NewPeriodicDepreciation:  sim.NewPeriodicDepreciation,
		RemainingMonths:          sim.RemainingMonths,
		Reason:                   strings.TrimSpace(dto.Reason),
		SupportingDocURL:         strings.TrimSpace(dto.SupportingDocURL),
		SupportingNotes:          strings.TrimSpace(dto.SupportingNotes),
		Status:                   domain.ReassessmentStatusDraft,
		RequestedByID:            reqID,
		RequestedByName:          reqName,
		RequestedByEmail:         actor.EmailFrom(ctx),
		RequestedAt:              &now,
	}

	if err := uc.repo.CreateReassessment(ctx, re); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create asset reassessment")
	}

	writeAssetAuditLog(ctx, uc.repo, a.ID, book.BookType, "reassessment_created", &re.ID, re.EffectiveDate, re.Reason, book, re)

	if dto.SubmitNow {
		return uc.SubmitReassessment(ctx, re.ID)
	}
	return ToReassessmentResponse(re, a), nil
}

func (uc *assetsUseCase) UpdateReassessment(ctx context.Context, reassessmentID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status != domain.ReassessmentStatusDraft && re.Status != domain.ReassessmentStatusRejected && re.Status != domain.ReassessmentStatusRevised {
		return nil, apperrors.NewBadRequest("Hanya draft, rejected, atau revised reassessment yang dapat diedit")
	}

	dto.BookType = re.BookType
	a, book, sim, newBasis, newLifeMonths, newFreq, err := uc.prepareReassessment(ctx, re.AssetID, dto, true)
	if err != nil {
		return nil, err
	}

	before := *re
	if re.Status == domain.ReassessmentStatusRejected {
		re.Status = domain.ReassessmentStatusRevised
		re.RejectionReason = ""
		re.ApprovedByName = ""
		re.ApprovedAt = nil
		re.ApprovalRequestID = nil
	}
	re.EffectiveDate = sim.EffectiveDate
	re.NewResidualValue = sim.NewResidualValue
	re.NewResidualValueBasis = newBasis
	re.NewUsefulLifeMonths = newLifeMonths
	re.NewDepreciationFrequency = newFreq
	re.AccumulatedBefore = sim.AccumulatedBefore
	re.NBVAtEffectiveDate = sim.NBVAtEffectiveDate
	re.OldPeriodicDepreciation = sim.OldPeriodicDepreciation
	re.NewPeriodicDepreciation = sim.NewPeriodicDepreciation
	re.RemainingMonths = sim.RemainingMonths
	re.Reason = strings.TrimSpace(dto.Reason)
	re.SupportingDocURL = strings.TrimSpace(dto.SupportingDocURL)
	re.SupportingNotes = strings.TrimSpace(dto.SupportingNotes)

	if err := uc.repo.UpdateReassessment(ctx, re); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update asset reassessment")
	}

	writeAssetAuditLog(ctx, uc.repo, a.ID, book.BookType, "reassessment_updated", &re.ID, re.EffectiveDate, re.Reason, before, re)

	if dto.SubmitNow {
		return uc.SubmitReassessment(ctx, re.ID)
	}
	return ToReassessmentResponse(re, a), nil
}

func (uc *assetsUseCase) SubmitReassessment(ctx context.Context, reassessmentID uuid.UUID) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status != domain.ReassessmentStatusDraft && re.Status != domain.ReassessmentStatusRevised {
		return nil, apperrors.NewBadRequest("Only draft or revised reassessments can be submitted")
	}
	a, err := uc.repo.GetAssetByID(ctx, re.AssetID)
	if err != nil || a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}

	// Guard against postings recorded after draft creation.
	postings, err := uc.repo.ListDepreciationPostingsByBook(ctx, &re.AssetID, re.BookType, "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check postings")
	}
	effMonth := re.EffectiveDate[:7]
	if len(postings) > 0 && effMonth <= postings[len(postings)-1].Period {
		return nil, apperrors.NewBadRequest("Cannot submit: depreciation has already been posted up to " + postings[len(postings)-1].Period)
	}

	reqName := re.RequestedByName
	if actorName := actor.DisplayNameFrom(ctx); actorName != "" {
		reqName = actorName
	}
	if reqName == "" {
		reqName = "System"
	}

	approvalAmount := math.Abs(re.NewResidualValue - re.OldResidualValue)
	if approvalAmount <= 0 {
		approvalAmount = re.NBVAtEffectiveDate
	}

	if uc.approval == nil {
		if err := uc.FinalizeReassessmentApproved(ctx, re.ID, reqName+" (Auto-Approved)", "Disetujui otomatis (modul approval belum terkonfigurasi)", true); err != nil {
			return nil, err
		}
		updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
		return ToReassessmentResponse(updated, a), nil
	}

	summary := fmt.Sprintf("%s (%s) %s: Residu Rp %.0f -> Rp %.0f, Umur %d -> %d bln (Efektif %s)",
		a.AssetCode, a.Name, strings.ToUpper(re.BookType), re.OldResidualValue, re.NewResidualValue, re.OldUsefulLifeMonths, re.NewUsefulLifeMonths, re.EffectiveDate)

	submitRes, err := uc.approval.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
		DocumentType:   AssetReassessmentDocumentType,
		DocumentID:     re.ID,
		DocumentNumber: re.ReassessmentNumber,
		Amount:         approvalAmount,
		Summary:        summary,
		RequesterID:    re.RequestedByID,
		RequesterName:  reqName,
		RequesterEmail: re.RequestedByEmail,
	})
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to submit reassessment to approval engine")
	}

	if !submitRes.RequiresApproval {
		if err := uc.FinalizeReassessmentApproved(
			ctx,
			re.ID,
			reqName+" (Auto-Approved)",
			"Disetujui otomatis karena belum ada hierarki approval aktif untuk asset_reassessment",
			true,
		); err != nil {
			return nil, err
		}
		updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
		return ToReassessmentResponse(updated, a), nil
	}

	re.Status = domain.ReassessmentStatusPendingApproval
	if submitRes.Request != nil {
		re.ApprovalRequestID = &submitRes.Request.ID
	}
	if err := uc.repo.UpdateReassessment(ctx, re); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update reassessment status")
	}
	writeAssetAuditLog(ctx, uc.repo, a.ID, re.BookType, "reassessment_submitted", &re.ID, re.EffectiveDate, re.Reason, nil, re)
	return ToReassessmentResponse(re, a), nil
}

func (uc *assetsUseCase) FinalizeReassessmentApproved(ctx context.Context, reassessmentID uuid.UUID, approverName string, comments string, autoApproved bool) error {
	return uc.repo.RunInTx(ctx, func(txRepo domain.AssetsRepository) error {
		re, err := txRepo.GetReassessmentByID(ctx, reassessmentID)
		if err != nil {
			return apperrors.NewInternal(err, "Failed to load reassessment")
		}
		if re == nil {
			return apperrors.NewNotFound("Asset reassessment not found")
		}
		if re.Status == domain.ReassessmentStatusApproved {
			return nil
		}
		if re.Status != domain.ReassessmentStatusDraft && re.Status != domain.ReassessmentStatusRevised && re.Status != domain.ReassessmentStatusPendingApproval {
			return apperrors.NewBadRequest("Reassessment cannot be approved from status: " + re.Status)
		}

		postings, err := txRepo.ListDepreciationPostingsByBook(ctx, &re.AssetID, re.BookType, "")
		if err != nil {
			return apperrors.NewInternal(err, "Failed to check postings")
		}
		effMonth := re.EffectiveDate[:7]
		for _, p := range postings {
			if p.Period >= effMonth {
				return apperrors.NewBadRequest("Cannot apply reassessment: depreciation already posted for period " + p.Period)
			}
		}

		a, err := txRepo.GetAssetByID(ctx, re.AssetID)
		if err != nil || a == nil {
			return apperrors.NewNotFound("Asset not found")
		}
		book, err := txRepo.GetBook(ctx, re.AssetID, re.BookType)
		if err != nil || book == nil {
			return apperrors.NewNotFound("Depreciation book not found")
		}

		beforeBook := *book
		now := time.Now()
		book.ResidualValue = re.NewResidualValue
		book.ResidualValueBasis = re.NewResidualValueBasis
		book.UsefulLifeMonths = re.NewUsefulLifeMonths
		book.DepreciationFrequency = re.NewDepreciationFrequency
		rid := re.ID
		book.ActiveReassessmentID = &rid
		book.LastReassessedAt = &now
		if err := txRepo.UpdateBook(ctx, book); err != nil {
			return apperrors.NewInternal(err, "Failed to apply reassessment to book")
		}

		if re.BookType == domain.BookTypeCommercial {
			a.UsefulLifeYears = int(math.Max(1, math.Round(float64(re.NewUsefulLifeMonths)/12.0)))
			if err := txRepo.UpdateAsset(ctx, a); err != nil {
				return apperrors.NewInternal(err, "Failed to sync asset useful life")
			}
		}

		if strings.TrimSpace(approverName) == "" {
			approverName = actor.DisplayNameFrom(ctx)
		}
		if strings.TrimSpace(approverName) == "" {
			approverName = "Approver"
		}
		re.Status = domain.ReassessmentStatusApproved
		re.AutoApproved = autoApproved
		re.ApprovedByName = approverName
		re.ApprovedAt = &now
		re.ApprovalComments = strings.TrimSpace(comments)
		if err := txRepo.UpdateReassessment(ctx, re); err != nil {
			return apperrors.NewInternal(err, "Failed to mark reassessment approved")
		}

		action := "reassessment_approved"
		if autoApproved {
			action = "reassessment_auto_approved"
		}
		writeAssetAuditLog(ctx, txRepo, a.ID, re.BookType, action, &re.ID, re.EffectiveDate, re.Reason, beforeBook, *book)
		return nil
	})
}

func (uc *assetsUseCase) FinalizeReassessmentRejected(ctx context.Context, reassessmentID uuid.UUID, reason string, actorName string) error {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to load reassessment")
	}
	if re == nil {
		return apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status == domain.ReassessmentStatusRejected {
		return nil
	}
	if re.Status != domain.ReassessmentStatusPendingApproval && re.Status != domain.ReassessmentStatusDraft {
		return apperrors.NewBadRequest("Reassessment cannot be rejected from status: " + re.Status)
	}
	if strings.TrimSpace(actorName) == "" {
		actorName = actor.DisplayNameFrom(ctx)
	}
	now := time.Now()
	re.Status = domain.ReassessmentStatusRejected
	re.RejectedByName = actorName
	re.RejectedAt = &now
	re.RejectionReason = strings.TrimSpace(reason)
	if err := uc.repo.UpdateReassessment(ctx, re); err != nil {
		return apperrors.NewInternal(err, "Failed to mark reassessment rejected")
	}
	writeAssetAuditLog(ctx, uc.repo, re.AssetID, re.BookType, "reassessment_rejected", &re.ID, re.EffectiveDate, re.RejectionReason, nil, re)
	return nil
}

func (uc *assetsUseCase) ApproveReassessment(ctx context.Context, reassessmentID uuid.UUID, comments string) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status != domain.ReassessmentStatusPendingApproval {
		return nil, apperrors.NewBadRequest("Reassessment is not awaiting approval")
	}

	actorName := actor.DisplayNameFrom(ctx)
	actorRole := ""
	if roles := actor.RolesFrom(ctx); len(roles) > 0 {
		actorRole = roles[0]
	}

	if uc.approval != nil {
		req, err := uc.approval.GetActiveRequestForDocument(ctx, AssetReassessmentDocumentType, re.ID)
		if err == nil && req != nil {
			if _, err := uc.approval.ApproveStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: actorRole,
				Comments:  comments,
			}); err != nil {
				return nil, err
			}
			updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
			a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
			return ToReassessmentResponse(updated, a), nil
		}
	}

	if err := uc.FinalizeReassessmentApproved(ctx, re.ID, actorName, comments, false); err != nil {
		return nil, err
	}
	updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
	a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
	return ToReassessmentResponse(updated, a), nil
}

func (uc *assetsUseCase) RejectReassessment(ctx context.Context, reassessmentID uuid.UUID, reason string) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status != domain.ReassessmentStatusPendingApproval {
		return nil, apperrors.NewBadRequest("Reassessment is not awaiting approval")
	}
	if strings.TrimSpace(reason) == "" {
		return nil, apperrors.NewBadRequest("Rejection reason is required")
	}

	actorName := actor.DisplayNameFrom(ctx)
	actorRole := ""
	if roles := actor.RolesFrom(ctx); len(roles) > 0 {
		actorRole = roles[0]
	}

	if uc.approval != nil {
		req, err := uc.approval.GetActiveRequestForDocument(ctx, AssetReassessmentDocumentType, re.ID)
		if err == nil && req != nil {
			if _, err := uc.approval.RejectStep(ctx, req.ID, approvalApp.ActOnStepDTO{
				ActorName: actorName,
				ActorRole: actorRole,
				Comments:  reason,
			}); err != nil {
				return nil, err
			}
			updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
			a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
			return ToReassessmentResponse(updated, a), nil
		}
	}

	if err := uc.FinalizeReassessmentRejected(ctx, re.ID, reason, actorName); err != nil {
		return nil, err
	}
	updated, _ := uc.repo.GetReassessmentByID(ctx, re.ID)
	a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
	return ToReassessmentResponse(updated, a), nil
}

func (uc *assetsUseCase) CancelReassessment(ctx context.Context, reassessmentID uuid.UUID) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, reassessmentID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	if re.Status != domain.ReassessmentStatusDraft {
		return nil, apperrors.NewBadRequest("Only draft reassessments can be cancelled")
	}
	re.Status = domain.ReassessmentStatusCancelled
	if err := uc.repo.UpdateReassessment(ctx, re); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to cancel reassessment")
	}
	a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
	writeAssetAuditLog(ctx, uc.repo, re.AssetID, re.BookType, "reassessment_cancelled", &re.ID, re.EffectiveDate, "Dibatalkan oleh pengguna", nil, re)
	return ToReassessmentResponse(re, a), nil
}

func (uc *assetsUseCase) ListReassessments(ctx context.Context, assetID *uuid.UUID, bookType string, status string) ([]ReassessmentResponseDTO, error) {
	if bookType != "" {
		var err error
		bookType, err = normalizeBookType(bookType)
		if err != nil {
			return nil, err
		}
	}
	items, err := uc.repo.ListReassessments(ctx, assetID, bookType, strings.TrimSpace(status))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list reassessments")
	}
	if len(items) == 0 {
		return []ReassessmentResponseDTO{}, nil
	}
	assets, _ := uc.repo.ListAllAssets(ctx)
	assetByID := make(map[uuid.UUID]*domain.FixedAsset, len(assets))
	for i := range assets {
		assetByID[assets[i].ID] = &assets[i]
	}
	out := make([]ReassessmentResponseDTO, 0, len(items))
	for i := range items {
		out = append(out, *ToReassessmentResponse(&items[i], assetByID[items[i].AssetID]))
	}
	return out, nil
}

func (uc *assetsUseCase) GetReassessmentByID(ctx context.Context, id uuid.UUID) (*ReassessmentResponseDTO, error) {
	re, err := uc.repo.GetReassessmentByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get reassessment")
	}
	if re == nil {
		return nil, apperrors.NewNotFound("Asset reassessment not found")
	}
	a, _ := uc.repo.GetAssetByID(ctx, re.AssetID)
	return ToReassessmentResponse(re, a), nil
}

func (uc *assetsUseCase) ListAssetAuditLogs(ctx context.Context, assetID uuid.UUID) ([]AssetAuditLogDTO, error) {
	a, err := uc.repo.GetAssetByID(ctx, assetID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	logs, err := uc.repo.ListAuditLogsByAsset(ctx, assetID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list audit logs")
	}
	out := make([]AssetAuditLogDTO, len(logs))
	for i, l := range logs {
		out[i] = ToAuditLogDTO(l)
	}
	return out, nil
}
