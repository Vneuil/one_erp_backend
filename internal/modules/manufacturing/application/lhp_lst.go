package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/doclock"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DTOs for LHP (PRO-002-LHP)
type CreateLHPItemInput struct {
	ItemNo                 int     `json:"itemNo"`
	RawMaterialCode        string  `json:"rawMaterialCode"`
	ProductName            string  `json:"productName"`
	BatchNo                string  `json:"batchNo"`
	UnitPcs                int     `json:"unitPcs"`
	PrimaryPackagingType   string  `json:"primaryPackagingType,omitempty"`
	PrimaryPackagingCode   string  `json:"primaryPackagingCode,omitempty"`
	SecondaryPackagingType string  `json:"secondaryPackagingType,omitempty"`
	SecondaryPackagingCode string  `json:"secondaryPackagingCode,omitempty"`
	WeightPerPackKg        float64 `json:"weightPerPackKg"`
	TotalWeightKg          float64 `json:"totalWeightKg"`
	StickerNo              string  `json:"stickerNo,omitempty"`
	RemainingStockKg       float64 `json:"remainingStockKg,omitempty"`
	BuyerName              string     `json:"buyerName,omitempty"`
	PJDID                  *uuid.UUID `json:"pjdId,omitempty"`
	PJDDocumentNo          string     `json:"pjdDocumentNo,omitempty"`
	Notes                  string     `json:"notes,omitempty"`
}

type CreateLHPInput struct {
	DocumentCode        string               `json:"documentCode,omitempty"`
	RevisionCode        string               `json:"revisionCode,omitempty"`
	ProductionOrderID   *uuid.UUID           `json:"productionOrderId,omitempty"`
	OrderNumber         string               `json:"orderNumber,omitempty"`
	FairtradeStatus     string               `json:"fairtradeStatus"`
	Certifications      string               `json:"certifications,omitempty"`
	PackingDate         string               `json:"packingDate"`
	PackingStartTime    string               `json:"packingStartTime,omitempty"`
	PackingEndTime      string               `json:"packingEndTime,omitempty"`
	EvaluationNotes     string               `json:"evaluationNotes,omitempty"`
	Notes               string               `json:"notes,omitempty"`
	ProductionPIC       string               `json:"productionPic"`
	ProductionSignDate  *string              `json:"productionSignDate,omitempty"`
	AdminPIC            string               `json:"adminPic"`
	AdminSignDate       *string              `json:"adminSignDate,omitempty"`
	Items               []CreateLHPItemInput `json:"items"`
}

type UpdateLHPInput struct {
	DocumentCode       string               `json:"documentCode,omitempty"`
	RevisionCode       string               `json:"revisionCode,omitempty"`
	FairtradeStatus    string               `json:"fairtradeStatus,omitempty"`
	Certifications     string               `json:"certifications,omitempty"`
	PackingDate        string               `json:"packingDate,omitempty"`
	PackingStartTime   string               `json:"packingStartTime,omitempty"`
	PackingEndTime     string               `json:"packingEndTime,omitempty"`
	EvaluationNotes    string               `json:"evaluationNotes,omitempty"`
	Notes              string               `json:"notes,omitempty"`
	ProductionPIC      string               `json:"productionPic,omitempty"`
	ProductionSignDate *string              `json:"productionSignDate,omitempty"`
	AdminPIC           string               `json:"adminPic,omitempty"`
	AdminSignDate      *string              `json:"adminSignDate,omitempty"`
	Status             string               `json:"status,omitempty"`
	Items              []CreateLHPItemInput `json:"items,omitempty"`
}

// DTOs for LST (GDG-009-LST)
type CreateLSTItemInput struct {
	ItemNo      int     `json:"itemNo"`
	ItemName    string  `json:"itemName"`
	ItemCode    string  `json:"itemCode"`
	BatchNo     string  `json:"batchNo"`
	UnitKg      float64 `json:"unitKg"`
	Packaging   string  `json:"packaging"`
	BuyerName     string `json:"buyerName,omitempty"`
	PJDDocumentNo string `json:"pjdDocumentNo,omitempty"`
	QuantityPcs   int    `json:"quantityPcs"`
	Notes       string  `json:"notes,omitempty"`
}

type CreateLSTInput struct {
	LHPID               *uuid.UUID           `json:"lhpId,omitempty"`
	LHPReportNo         string               `json:"lhpReportNo,omitempty"`
	FairtradeStatus     string               `json:"fairtradeStatus"`
	FromDepartment      string               `json:"fromDepartment,omitempty"`
	ToDepartment        string               `json:"toDepartment,omitempty"`
	HandoverDate        string               `json:"handoverDate"`
	Notes               string               `json:"notes,omitempty"`
	HandedOverBy        string               `json:"handedOverBy"`
	HandedOverSignDate  *string              `json:"handedOverSignDate,omitempty"`
	VerifiedByQC        string               `json:"verifiedByQc,omitempty"`
	VerifiedSignDate    *string              `json:"verifiedSignDate,omitempty"`
	ReceivedByWarehouse string               `json:"receivedByWarehouse,omitempty"`
	ReceivedSignDate    *string              `json:"receivedSignDate,omitempty"`
	Items               []CreateLSTItemInput `json:"items"`
}

type UpdateLSTInput struct {
	FairtradeStatus     string               `json:"fairtradeStatus,omitempty"`
	FromDepartment      string               `json:"fromDepartment,omitempty"`
	ToDepartment        string               `json:"toDepartment,omitempty"`
	HandoverDate        string               `json:"handoverDate,omitempty"`
	Notes               string               `json:"notes,omitempty"`
	HandedOverBy        string               `json:"handedOverBy,omitempty"`
	HandedOverSignDate  *string              `json:"handedOverSignDate,omitempty"`
	VerifiedByQC        string               `json:"verifiedByQc,omitempty"`
	VerifiedSignDate    *string              `json:"verifiedSignDate,omitempty"`
	ReceivedByWarehouse string               `json:"receivedByWarehouse,omitempty"`
	ReceivedSignDate    *string              `json:"receivedSignDate,omitempty"`
	Status              string               `json:"status,omitempty"`
	Items               []CreateLSTItemInput `json:"items,omitempty"`
}

// Generate next LHP Report No (LHP-001-1126)
func (uc *manufacturingUseCase) generateLHPNumber(ctx context.Context, packingDate string) (string, error) {
	return docseq.Next(ctx, uc.repo, "LHP", packingDate)
}

// Generate next LST Report No (LST-001-1126)
func (uc *manufacturingUseCase) generateLSTNumber(ctx context.Context, handoverDate string) (string, error) {
	return docseq.Next(ctx, uc.repo, "LST", handoverDate)
}

func wrapNotFoundOrInternal(err error, notFoundMsg, internalMsg string) error {
	if err == nil {
		return nil
	}
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.NewNotFound(notFoundMsg)
	}
	return apperrors.NewInternal(err, internalMsg)
}

func validateLHPItems(items []CreateLHPItemInput) error {
	if len(items) == 0 {
		return apperrors.NewBadRequest("Gagal menyimpan. Minimal harus ada 1 item produk.")
	}
	for i, it := range items {
		suffix := ""
		if len(items) > 1 {
			suffix = fmt.Sprintf(" pada item #%d", i+1)
		}
		if strings.TrimSpace(it.ProductName) == "" {
			return apperrors.NewBadRequest("Gagal menyimpan. Nama produk" + suffix + " wajib diisi.")
		}
		if strings.TrimSpace(it.BatchNo) == "" {
			return apperrors.NewBadRequest("Gagal menyimpan. Nomor batch" + suffix + " wajib diisi.")
		}
		if it.UnitPcs <= 0 {
			return apperrors.NewBadRequest("Gagal menyimpan. Unit (Pcs)" + suffix + " masih 0. Jumlah unit harus lebih dari 0.")
		}
		if it.WeightPerPackKg <= 0 {
			return apperrors.NewBadRequest("Gagal menyimpan. Berat per kemasan (Kg)" + suffix + " harus lebih dari 0.")
		}
		if it.RemainingStockKg < 0 {
			return apperrors.NewBadRequest("Gagal menyimpan. Sisa bahan (Kg)" + suffix + " tidak boleh bernilai negatif.")
		}
	}
	return nil
}

func validateLSTItems(items []CreateLSTItemInput) error {
	if len(items) == 0 {
		return apperrors.NewBadRequest("Gagal menyimpan. Minimal harus ada 1 item barang serah terima.")
	}
	for i, it := range items {
		suffix := ""
		if len(items) > 1 {
			suffix = fmt.Sprintf(" pada item #%d", i+1)
		}
		if strings.TrimSpace(it.ItemName) == "" {
			return apperrors.NewBadRequest("Gagal menyimpan. Nama barang" + suffix + " wajib diisi.")
		}
		if it.QuantityPcs <= 0 {
			return apperrors.NewBadRequest("Gagal menyimpan. Jumlah (Pcs)" + suffix + " masih 0. Jumlah harus lebih dari 0.")
		}
		if it.UnitKg <= 0 {
			return apperrors.NewBadRequest("Gagal menyimpan. Berat total (Kg)" + suffix + " harus lebih dari 0.")
		}
	}
	return nil
}

// LHP Use Case methods
func (uc *manufacturingUseCase) CreateLHP(ctx context.Context, input CreateLHPInput) (*domain.ProductionOutputReport, error) {
	if strings.TrimSpace(input.PackingDate) == "" {
		return nil, apperrors.NewBadRequest("Gagal menyimpan. Tanggal packing wajib diisi.")
	}
	if err := validateLHPItems(input.Items); err != nil {
		return nil, err
	}

	reportNo, err := uc.generateLHPNumber(ctx, input.PackingDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "failed to generate LHP number")
	}

	fairtrade := input.FairtradeStatus
	if fairtrade == "" {
		fairtrade = "NON FAIRTRADE"
	}
	certs := input.Certifications
	if certs == "" {
		certs = "NATURAL"
	}

	var totalWeight float64
	var totalPcs int
	var items []domain.ProductionOutputReportItem

	reportID := uuid.New()
	for i, it := range input.Items {
		itemNo := it.ItemNo
		if itemNo <= 0 {
			itemNo = i + 1
		}
		itemTotalWeight := it.TotalWeightKg
		if itemTotalWeight == 0 && it.WeightPerPackKg > 0 && it.UnitPcs > 0 {
			itemTotalWeight = it.WeightPerPackKg * float64(it.UnitPcs)
		}
		totalWeight += itemTotalWeight
		totalPcs += it.UnitPcs

		items = append(items, domain.ProductionOutputReportItem{
			BaseEntity:             types.BaseEntity{ID: uuid.New()},
			ReportID:               reportID,
			ItemNo:                 itemNo,
			RawMaterialCode:        it.RawMaterialCode,
			ProductName:            it.ProductName,
			BatchNo:                it.BatchNo,
			UnitPcs:                it.UnitPcs,
			PrimaryPackagingType:   it.PrimaryPackagingType,
			PrimaryPackagingCode:   it.PrimaryPackagingCode,
			SecondaryPackagingType: it.SecondaryPackagingType,
			SecondaryPackagingCode: it.SecondaryPackagingCode,
			WeightPerPackKg:        it.WeightPerPackKg,
			TotalWeightKg:          itemTotalWeight,
			StickerNo:              it.StickerNo,
			RemainingStockKg:       it.RemainingStockKg,
			BuyerName:              it.BuyerName,
			PJDID:                  it.PJDID,
			PJDDocumentNo:          it.PJDDocumentNo,
			Notes:                  it.Notes,
		})
	}

	docCode := strings.TrimSpace(input.DocumentCode)
	if docCode == "" {
		docCode = "PRO-002-LHP"
	}
	revCode := strings.TrimSpace(input.RevisionCode)
	if revCode == "" {
		revCode = "00"
	}
	report := &domain.ProductionOutputReport{
		BaseEntity:         types.BaseEntity{ID: reportID, CreatedAt: time.Now(), UpdatedAt: time.Now()},
		ReportNo:           reportNo,
		DocumentCode:       docCode,
		RevisionCode:       revCode,
		ProductionOrderID:  input.ProductionOrderID,
		OrderNumber:        input.OrderNumber,
		FairtradeStatus:    fairtrade,
		Certifications:     certs,
		PackingDate:        input.PackingDate,
		PackingStartTime:   input.PackingStartTime,
		PackingEndTime:     input.PackingEndTime,
		EvaluationNotes:    input.EvaluationNotes,
		Notes:              input.Notes,
		ProductionPIC:      input.ProductionPIC,
		ProductionSignDate: input.ProductionSignDate,
		AdminPIC:           input.AdminPIC,
		AdminSignDate:      input.AdminSignDate,
		Status:             types.DocStatusDraft,
		TotalWeightKg:      totalWeight,
		TotalQuantityPcs:   totalPcs,
		Items:              items,
	}

	if err := uc.repo.CreateLHP(ctx, report); err != nil {
		return nil, apperrors.NewInternal(err, "failed to create LHP")
	}

	return report, nil
}

func (uc *manufacturingUseCase) GetLHP(ctx context.Context, id uuid.UUID) (*domain.ProductionOutputReport, error) {
	rep, err := uc.repo.GetLHPByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to get LHP")
	}
	return rep, nil
}

func (uc *manufacturingUseCase) ListLHP(ctx context.Context, orderID *uuid.UUID, batchNo, status string) ([]domain.ProductionOutputReport, error) {
	reps, err := uc.repo.ListLHP(ctx, orderID, batchNo, status)
	if err != nil {
		return nil, apperrors.NewInternal(err, "failed to list LHP")
	}
	return reps, nil
}

func (uc *manufacturingUseCase) UpdateLHP(ctx context.Context, id uuid.UUID, input UpdateLHPInput) (*domain.ProductionOutputReport, error) {
	existing, err := uc.repo.GetLHPByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to get LHP")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.Status); err != nil {
		return nil, err
	}
	if len(input.Items) > 0 {
		if err := validateLHPItems(input.Items); err != nil {
			return nil, err
		}
	}

	if input.FairtradeStatus != "" {
		existing.FairtradeStatus = input.FairtradeStatus
	}
	if input.Certifications != "" {
		existing.Certifications = input.Certifications
	}
	if input.PackingDate != "" {
		existing.PackingDate = input.PackingDate
	}
	if input.PackingStartTime != "" {
		existing.PackingStartTime = input.PackingStartTime
	}
	if input.PackingEndTime != "" {
		existing.PackingEndTime = input.PackingEndTime
	}
	if input.EvaluationNotes != "" {
		existing.EvaluationNotes = input.EvaluationNotes
	}
	if input.Notes != "" {
		existing.Notes = input.Notes
	}
	if input.ProductionPIC != "" {
		existing.ProductionPIC = input.ProductionPIC
	}
	if input.ProductionSignDate != nil {
		existing.ProductionSignDate = input.ProductionSignDate
	}
	if input.AdminPIC != "" {
		existing.AdminPIC = input.AdminPIC
	}
	if input.AdminSignDate != nil {
		existing.AdminSignDate = input.AdminSignDate
	}
	if input.Status != "" {
		existing.Status = input.Status
	}

	if len(input.Items) > 0 {
		var totalWeight float64
		var totalPcs int
		var items []domain.ProductionOutputReportItem
		for i, it := range input.Items {
			itemNo := it.ItemNo
			if itemNo <= 0 {
				itemNo = i + 1
			}
			itemTotalWeight := it.TotalWeightKg
			if itemTotalWeight == 0 && it.WeightPerPackKg > 0 && it.UnitPcs > 0 {
				itemTotalWeight = it.WeightPerPackKg * float64(it.UnitPcs)
			}
			totalWeight += itemTotalWeight
			totalPcs += it.UnitPcs

			items = append(items, domain.ProductionOutputReportItem{
				BaseEntity:             types.BaseEntity{ID: uuid.New()},
				ReportID:               existing.ID,
				ItemNo:                 itemNo,
				RawMaterialCode:        it.RawMaterialCode,
				ProductName:            it.ProductName,
				BatchNo:                it.BatchNo,
				UnitPcs:                it.UnitPcs,
				PrimaryPackagingType:   it.PrimaryPackagingType,
				PrimaryPackagingCode:   it.PrimaryPackagingCode,
				SecondaryPackagingType: it.SecondaryPackagingType,
				SecondaryPackagingCode: it.SecondaryPackagingCode,
				WeightPerPackKg:        it.WeightPerPackKg,
				TotalWeightKg:          itemTotalWeight,
				StickerNo:              it.StickerNo,
				RemainingStockKg:       it.RemainingStockKg,
				BuyerName:              it.BuyerName,
				Notes:                  it.Notes,
			})
		}
		existing.Items = items
		existing.TotalWeightKg = totalWeight
		existing.TotalQuantityPcs = totalPcs
	}
	existing.UpdatedAt = time.Now()

	if err := uc.repo.UpdateLHP(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to update LHP")
	}

	return existing, nil
}

func (uc *manufacturingUseCase) DeleteLHP(ctx context.Context, id uuid.UUID) error {
	existing, err := uc.repo.GetLHPByID(ctx, id)
	if err != nil {
		return wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to get LHP")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.Status); err != nil {
		return err
	}
	if err := uc.repo.DeleteLHP(ctx, id); err != nil {
		return wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to delete LHP")
	}
	return nil
}

func (uc *manufacturingUseCase) PostLHP(ctx context.Context, id uuid.UUID) (*domain.ProductionOutputReport, error) {
	existing, err := uc.repo.GetLHPByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to get LHP")
	}
	if doclock.IsDocumentFinal(existing.Status) {
		return nil, apperrors.NewConflict("Laporan Hasil Produksi sudah diposting (final)")
	}
	now := time.Now()
	existing.Status = types.DocStatusPosted
	existing.PostedAt = &now
	existing.PostedBy = actor.DisplayNameFrom(ctx)
	existing.UpdatedAt = now
	if err := uc.repo.UpdateLHP(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to post LHP")
	}
	return existing, nil
}

// LST Use Case methods
func (uc *manufacturingUseCase) CreateLST(ctx context.Context, input CreateLSTInput) (*domain.HandoverReport, error) {
	if strings.TrimSpace(input.HandoverDate) == "" {
		return nil, apperrors.NewBadRequest("Gagal menyimpan. Tanggal serah terima wajib diisi.")
	}
	if err := validateLSTItems(input.Items); err != nil {
		return nil, err
	}
	if uc.qcGateReader != nil {
		seenBatches := make(map[string]bool)
		for _, it := range input.Items {
			b := strings.TrimSpace(it.BatchNo)
			if b != "" && !seenBatches[b] {
				seenBatches[b] = true
				if err := uc.qcGateReader.CheckBatchReleaseGates(ctx, b, nil); err != nil {
					return nil, err
				}
			}
		}
	}

	reportNo, err := uc.generateLSTNumber(ctx, input.HandoverDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "failed to generate LST number")
	}

	fairtrade := input.FairtradeStatus
	if fairtrade == "" {
		fairtrade = "NON FAIRTRADE"
	}
	fromDept := input.FromDepartment
	if fromDept == "" {
		fromDept = "Produksi"
	}
	toDept := input.ToDepartment
	if toDept == "" {
		toDept = "Gudang"
	}

	var totalWeight float64
	var totalPcs int
	var items []domain.HandoverReportItem

	reportID := uuid.New()
	for i, it := range input.Items {
		itemNo := it.ItemNo
		if itemNo <= 0 {
			itemNo = i + 1
		}
		totalWeight += it.UnitKg
		totalPcs += it.QuantityPcs

		items = append(items, domain.HandoverReportItem{
			BaseEntity:  types.BaseEntity{ID: uuid.New()},
			ReportID:    reportID,
			ItemNo:      itemNo,
			ItemName:    it.ItemName,
			ItemCode:    it.ItemCode,
			BatchNo:     it.BatchNo,
			UnitKg:      it.UnitKg,
			Packaging:   it.Packaging,
			BuyerName:   it.BuyerName,
			PJDDocumentNo: it.PJDDocumentNo,
			QuantityPcs: it.QuantityPcs,
			Notes:       it.Notes,
		})
	}

	report := &domain.HandoverReport{
		BaseEntity:          types.BaseEntity{ID: reportID, CreatedAt: time.Now(), UpdatedAt: time.Now()},
		ReportNo:            reportNo,
		DocumentCode:        "GDG-009-LST",
		RevisionCode:        "00",
		LHPID:               input.LHPID,
		LHPReportNo:         input.LHPReportNo,
		FairtradeStatus:     fairtrade,
		FromDepartment:      fromDept,
		ToDepartment:        toDept,
		HandoverDate:        input.HandoverDate,
		Notes:               input.Notes,
		HandedOverBy:        input.HandedOverBy,
		HandedOverSignDate:  input.HandedOverSignDate,
		VerifiedByQC:        input.VerifiedByQC,
		VerifiedSignDate:    input.VerifiedSignDate,
		ReceivedByWarehouse: input.ReceivedByWarehouse,
		ReceivedSignDate:    input.ReceivedSignDate,
		Status:              "draft",
		TotalQuantityPcs:    totalPcs,
		TotalWeightKg:       totalWeight,
		Items:               items,
	}

	if err := uc.repo.CreateLST(ctx, report); err != nil {
		return nil, apperrors.NewInternal(err, "failed to create LST")
	}

	return report, nil
}

func (uc *manufacturingUseCase) GetLST(ctx context.Context, id uuid.UUID) (*domain.HandoverReport, error) {
	rep, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	return rep, nil
}

func (uc *manufacturingUseCase) ListLST(ctx context.Context, lhpID *uuid.UUID, batchNo, status string) ([]domain.HandoverReport, error) {
	reps, err := uc.repo.ListLST(ctx, lhpID, batchNo, status)
	if err != nil {
		return nil, apperrors.NewInternal(err, "failed to list LST")
	}
	return reps, nil
}

func (uc *manufacturingUseCase) UpdateLST(ctx context.Context, id uuid.UUID, input UpdateLSTInput) (*domain.HandoverReport, error) {
	existing, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.Status); err != nil {
		return nil, err
	}
	if len(input.Items) > 0 {
		if err := validateLSTItems(input.Items); err != nil {
			return nil, err
		}
	}

	if input.FairtradeStatus != "" {
		existing.FairtradeStatus = input.FairtradeStatus
	}
	if input.FromDepartment != "" {
		existing.FromDepartment = input.FromDepartment
	}
	if input.ToDepartment != "" {
		existing.ToDepartment = input.ToDepartment
	}
	if input.HandoverDate != "" {
		existing.HandoverDate = input.HandoverDate
	}
	if input.Notes != "" {
		existing.Notes = input.Notes
	}
	if input.HandedOverBy != "" {
		existing.HandedOverBy = input.HandedOverBy
	}
	if input.HandedOverSignDate != nil {
		existing.HandedOverSignDate = input.HandedOverSignDate
	}
	if input.VerifiedByQC != "" {
		existing.VerifiedByQC = input.VerifiedByQC
	}
	if input.VerifiedSignDate != nil {
		existing.VerifiedSignDate = input.VerifiedSignDate
	}
	if input.ReceivedByWarehouse != "" {
		existing.ReceivedByWarehouse = input.ReceivedByWarehouse
	}
	if input.ReceivedSignDate != nil {
		existing.ReceivedSignDate = input.ReceivedSignDate
	}
	if input.Status != "" {
		existing.Status = input.Status
	}

	if len(input.Items) > 0 {
		var totalWeight float64
		var totalPcs int
		var items []domain.HandoverReportItem
		for i, it := range input.Items {
			itemNo := it.ItemNo
			if itemNo <= 0 {
				itemNo = i + 1
			}
			totalWeight += it.UnitKg
			totalPcs += it.QuantityPcs

			items = append(items, domain.HandoverReportItem{
				BaseEntity:  types.BaseEntity{ID: uuid.New()},
				ReportID:    existing.ID,
				ItemNo:      itemNo,
				ItemName:    it.ItemName,
				ItemCode:    it.ItemCode,
				BatchNo:     it.BatchNo,
				UnitKg:      it.UnitKg,
				Packaging:   it.Packaging,
				BuyerName:   it.BuyerName,
				QuantityPcs: it.QuantityPcs,
				Notes:       it.Notes,
			})
		}
		existing.Items = items
		existing.TotalWeightKg = totalWeight
		existing.TotalQuantityPcs = totalPcs
	}
	existing.UpdatedAt = time.Now()

	if err := uc.repo.UpdateLST(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to update LST")
	}

	return existing, nil
}

func (uc *manufacturingUseCase) VerifyLSTByQC(ctx context.Context, id uuid.UUID, qcName string) (*domain.HandoverReport, error) {
	existing, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	today := time.Now().Format("2006-01-02")
	existing.VerifiedByQC = qcName
	existing.VerifiedSignDate = &today
	existing.Status = "verified_qc"
	existing.UpdatedAt = time.Now()

	if err := uc.repo.UpdateLST(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to verify LST")
	}
	return existing, nil
}

func (uc *manufacturingUseCase) AcceptLSTByWarehouse(ctx context.Context, id uuid.UUID, warehouseName string) (*domain.HandoverReport, error) {
	existing, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	if existing.Status != "verified_qc" {
		return nil, apperrors.NewBadRequest("LST harus diverifikasi QC (verified_qc) terlebih dahulu sebelum diterima gudang")
	}
	if uc.qcGateReader != nil {
		seenBatches := make(map[string]bool)
		for _, it := range existing.Items {
			b := strings.TrimSpace(it.BatchNo)
			if b != "" && !seenBatches[b] {
				seenBatches[b] = true
				if err := uc.qcGateReader.CheckBatchReleaseGates(ctx, b, nil); err != nil {
					return nil, err
				}
			}
		}
	}
	today := time.Now().Format("2006-01-02")
	existing.ReceivedByWarehouse = warehouseName
	existing.ReceivedSignDate = &today
	existing.Status = "accepted_warehouse"
	existing.UpdatedAt = time.Now()

	if err := uc.repo.UpdateLST(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to accept LST by warehouse")
	}
	return existing, nil
}

func (uc *manufacturingUseCase) DeleteLST(ctx context.Context, id uuid.UUID) error {
	existing, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.Status); err != nil {
		return err
	}
	if err := uc.repo.DeleteLST(ctx, id); err != nil {
		return wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to delete LST")
	}
	return nil
}

func (uc *manufacturingUseCase) PostLST(ctx context.Context, id uuid.UUID) (*domain.HandoverReport, error) {
	existing, err := uc.repo.GetLSTByID(ctx, id)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Serah Terima tidak ditemukan.", "failed to get LST")
	}
	if doclock.IsDocumentFinal(existing.Status) {
		return nil, apperrors.NewConflict("Laporan Serah Terima sudah diposting (final)")
	}
	if uc.qcGateReader != nil {
		seenBatches := make(map[string]bool)
		for _, it := range existing.Items {
			b := strings.TrimSpace(it.BatchNo)
			if b != "" && !seenBatches[b] {
				seenBatches[b] = true
				if err := uc.qcGateReader.CheckBatchReleaseGates(ctx, b, nil); err != nil {
					return nil, err
				}
			}
		}
	}
	now := time.Now()
	existing.Status = types.DocStatusPosted
	existing.PostedAt = &now
	existing.PostedBy = actor.DisplayNameFrom(ctx)
	existing.UpdatedAt = now
	if err := uc.repo.UpdateLST(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "failed to post LST")
	}
	return existing, nil
}

// Generate LST from existing LHP
func (uc *manufacturingUseCase) GenerateLSTFromLHP(ctx context.Context, lhpID uuid.UUID, createdBy string) (*domain.HandoverReport, error) {
	lhp, err := uc.repo.GetLHPByID(ctx, lhpID)
	if err != nil {
		return nil, wrapNotFoundOrInternal(err, "Laporan Hasil Produksi tidak ditemukan.", "failed to get LHP")
	}
	if lhp.Status == "transferred" {
		return nil, apperrors.NewConflict("Laporan Hasil Produksi ini sudah diserahterimakan ke LST.")
	}
	if len(lhp.Items) == 0 {
		return nil, apperrors.NewBadRequest("Tidak dapat membuat LST karena LHP tidak memiliki item barang.")
	}

	var items []CreateLSTItemInput
	for _, it := range lhp.Items {
		packaging := it.PrimaryPackagingType
		if it.SecondaryPackagingType != "" {
			packaging += " / " + it.SecondaryPackagingType
		}
		items = append(items, CreateLSTItemInput{
			ItemNo:      it.ItemNo,
			ItemName:    it.ProductName,
			ItemCode:    it.RawMaterialCode,
			BatchNo:     it.BatchNo,
			UnitKg:      it.TotalWeightKg,
			Packaging:   packaging,
			BuyerName:   it.BuyerName,
			PJDDocumentNo: it.PJDDocumentNo,
			QuantityPcs: it.UnitPcs,
			Notes:       it.Notes,
		})
	}

	today := time.Now().Format("2006-01-02")
	handedOver := lhp.ProductionPIC
	if handedOver == "" {
		handedOver = createdBy
	}

	lst, err := uc.CreateLST(ctx, CreateLSTInput{
		LHPID:              &lhp.ID,
		LHPReportNo:        lhp.ReportNo,
		FairtradeStatus:    lhp.FairtradeStatus,
		FromDepartment:     "Produksi",
		ToDepartment:       "Gudang",
		HandoverDate:       today,
		Notes:              fmt.Sprintf("Diserahkan dari LHP %s", lhp.ReportNo),
		HandedOverBy:       handedOver,
		HandedOverSignDate: &today,
		Items:              items,
	})
	if err != nil {
		return nil, err
	}

	lhp.Status = "transferred"
	_ = uc.repo.UpdateLHP(ctx, lhp)

	return lst, nil
}
