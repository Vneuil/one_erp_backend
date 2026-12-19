package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/doclock"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// ─── MPN (QC-051-MPN) DTOs ───────────────────────────────────────────────────

type CreateCoolingLogDTO struct {
	CheckMonth        string     `json:"checkMonth,omitempty"`
	CheckDate         string     `json:"checkDate" validate:"required"`
	BatchNo           string     `json:"batchNo" validate:"required"`
	ProductionOrderID *uuid.UUID `json:"productionOrderId,omitempty"`
	ProductName       string     `json:"productName,omitempty"`
	CoolingStartTime  string     `json:"coolingStartTime" validate:"required"`
	CoolingEndTime    string     `json:"coolingEndTime" validate:"required"`
	InitialTemp       float64    `json:"initialTemp"`
	FinalTemp         float64    `json:"finalTemp"`
	AmbientTemp       float64    `json:"ambientTemp"`
	TargetTempMax     *float64   `json:"targetTempMax,omitempty"`
	PICName           string     `json:"picName" validate:"required"`
	QCVerifierName    string     `json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `json:"overallStatus,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

type UpdateCoolingLogDTO struct {
	CheckMonth        string     `json:"checkMonth,omitempty"`
	CheckDate         string     `json:"checkDate,omitempty"`
	BatchNo           string     `json:"batchNo,omitempty"`
	ProductionOrderID *uuid.UUID `json:"productionOrderId,omitempty"`
	ProductName       string     `json:"productName,omitempty"`
	CoolingStartTime  string     `json:"coolingStartTime,omitempty"`
	CoolingEndTime    string     `json:"coolingEndTime,omitempty"`
	InitialTemp       *float64   `json:"initialTemp,omitempty"`
	FinalTemp         *float64   `json:"finalTemp,omitempty"`
	AmbientTemp       *float64   `json:"ambientTemp,omitempty"`
	TargetTempMax     *float64   `json:"targetTempMax,omitempty"`
	PICName           string     `json:"picName,omitempty"`
	QCVerifierName    string     `json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `json:"overallStatus,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

// ─── Drum Closure (QC-052-MPD) DTOs ──────────────────────────────────────────

type CreateDrumClosureLogDTO struct {
	CheckMonth        string     `json:"checkMonth,omitempty"`
	CheckDate         string     `json:"checkDate" validate:"required"`
	BatchNo           string     `json:"batchNo" validate:"required"`
	ProductionOrderID *uuid.UUID `json:"productionOrderId,omitempty"`
	ProductName       string     `json:"productName,omitempty"`
	DrumNo            string     `json:"drumNo" validate:"required"`
	PackagingType     string     `json:"packagingType,omitempty"`
	ClosureTime       string     `json:"closureTime" validate:"required"`
	SealNo            string     `json:"sealNo,omitempty"`
	TempAtClosure     float64    `json:"tempAtClosure"`
	IsSealIntact      *bool      `json:"isSealIntact,omitempty"`
	IsCleanDry        *bool      `json:"isCleanDry,omitempty"`
	IsLabelMatched    *bool      `json:"isLabelMatched,omitempty"`
	PICName           string     `json:"picName" validate:"required"`
	QCVerifierName    string     `json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `json:"overallStatus,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

type UpdateDrumClosureLogDTO struct {
	CheckMonth        string     `json:"checkMonth,omitempty"`
	CheckDate         string     `json:"checkDate,omitempty"`
	BatchNo           string     `json:"batchNo,omitempty"`
	ProductionOrderID *uuid.UUID `json:"productionOrderId,omitempty"`
	ProductName       string     `json:"productName,omitempty"`
	DrumNo            string     `json:"drumNo,omitempty"`
	PackagingType     string     `json:"packagingType,omitempty"`
	ClosureTime       string     `json:"closureTime,omitempty"`
	SealNo            string     `json:"sealNo,omitempty"`
	TempAtClosure     *float64   `json:"tempAtClosure,omitempty"`
	IsSealIntact      *bool      `json:"isSealIntact,omitempty"`
	IsCleanDry        *bool      `json:"isCleanDry,omitempty"`
	IsLabelMatched    *bool      `json:"isLabelMatched,omitempty"`
	PICName           string     `json:"picName,omitempty"`
	QCVerifierName    string     `json:"qcVerifierName,omitempty"`
	QAVerifiedBy      string     `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate    string     `json:"qaVerifiedDate,omitempty"`
	OverallStatus     string     `json:"overallStatus,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

// ─── CPA (PRO-008-CPA) DTOs ──────────────────────────────────────────────────

type CreateEquipmentCleaningDTO struct {
	CheckMonth         string `json:"checkMonth,omitempty"`
	CheckDate          string `json:"checkDate" validate:"required"`
	Room               string `json:"room" validate:"required"`
	EquipmentName      string `json:"equipmentName" validate:"required"`
	MachineNo          string `json:"machineNo,omitempty"`
	CleaningType       string `json:"cleaningType,omitempty"`
	CleaningMethod     string `json:"cleaningMethod,omitempty"`
	SanitizerUsed      string `json:"sanitizerUsed,omitempty"`
	StartTime          string `json:"startTime" validate:"required"`
	EndTime            string `json:"endTime" validate:"required"`
	PreCleanCondition  string `json:"preCleanCondition,omitempty"`
	PostCleanCondition string `json:"postCleanCondition,omitempty"`
	IsCleanVerified    *bool  `json:"isCleanVerified,omitempty"`
	OperatorName       string `json:"operatorName" validate:"required"`
	QCVerifierName     string `json:"qcVerifierName,omitempty"`
	QAVerifiedBy       string `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate     string `json:"qaVerifiedDate,omitempty"`
	OverallStatus      string `json:"overallStatus,omitempty"`
	Notes              string `json:"notes,omitempty"`
}

type UpdateEquipmentCleaningDTO struct {
	CheckMonth         string `json:"checkMonth,omitempty"`
	CheckDate          string `json:"checkDate,omitempty"`
	Room               string `json:"room,omitempty"`
	EquipmentName      string `json:"equipmentName,omitempty"`
	MachineNo          string `json:"machineNo,omitempty"`
	CleaningType       string `json:"cleaningType,omitempty"`
	CleaningMethod     string `json:"cleaningMethod,omitempty"`
	SanitizerUsed      string `json:"sanitizerUsed,omitempty"`
	StartTime          string `json:"startTime,omitempty"`
	EndTime            string `json:"endTime,omitempty"`
	PreCleanCondition  string `json:"preCleanCondition,omitempty"`
	PostCleanCondition string `json:"postCleanCondition,omitempty"`
	IsCleanVerified    *bool  `json:"isCleanVerified,omitempty"`
	OperatorName       string `json:"operatorName,omitempty"`
	QCVerifierName     string `json:"qcVerifierName,omitempty"`
	QAVerifiedBy       string `json:"qaVerifiedBy,omitempty"`
	QAVerifiedDate     string `json:"qaVerifiedDate,omitempty"`
	OverallStatus      string `json:"overallStatus,omitempty"`
	Notes              string `json:"notes,omitempty"`
}

// ─── MPN UseCase ──────────────────────────────────────────────────────────────

func (uc *qcUseCase) CreateLiquidSugarCoolingLog(ctx context.Context, dto CreateCoolingLogDTO) (*domain.LiquidSugarCoolingLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" || strings.TrimSpace(dto.BatchNo) == "" {
		return nil, apperrors.NewBadRequest("Tanggal dan nomor batch wajib diisi")
	}
	if strings.TrimSpace(dto.CoolingStartTime) == "" || strings.TrimSpace(dto.CoolingEndTime) == "" {
		return nil, apperrors.NewBadRequest("Jam mulai dan selesai pendinginan wajib diisi")
	}
	if strings.TrimSpace(dto.PICName) == "" {
		return nil, apperrors.NewBadRequest("Nama PIC wajib diisi")
	}
	docNo, err := docseq.Next(ctx, uc.repo, "MPN", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen MPN")
	}
	targetMax := 35.0
	if dto.TargetTempMax != nil && *dto.TargetTempMax > 0 {
		targetMax = *dto.TargetTempMax
	}
	tempMet := dto.FinalTemp <= targetMax
	status := strings.TrimSpace(dto.OverallStatus)
	if status == "" {
		if tempMet {
			status = "passed"
		} else {
			status = "action_required"
		}
	}
	productName := strings.TrimSpace(dto.ProductName)
	if productName == "" {
		productName = "Nectar Syrup / Gula Cair"
	}
	item := &domain.LiquidSugarCoolingLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:       "QC-051-MPN",
		RevisionCode:       "00",
		CheckMonth:         monthFromDate(dto.CheckMonth, dto.CheckDate),
		CheckDate:          dto.CheckDate,
		BatchNo:            strings.TrimSpace(dto.BatchNo),
		ProductionOrderID:  dto.ProductionOrderID,
		ProductName:        productName,
		CoolingStartTime:   strings.TrimSpace(dto.CoolingStartTime),
		CoolingEndTime:     strings.TrimSpace(dto.CoolingEndTime),
		InitialTemp:        dto.InitialTemp,
		FinalTemp:          dto.FinalTemp,
		AmbientTemp:        dto.AmbientTemp,
		TargetTempMax:      targetMax,
		IsTempStandardMet:  tempMet,
		PICName:            strings.TrimSpace(dto.PICName),
		QCVerifierName:     strings.TrimSpace(dto.QCVerifierName),
		QAVerifiedBy:       strings.TrimSpace(dto.QAVerifiedBy),
		QAVerifiedDate:     strings.TrimSpace(dto.QAVerifiedDate),
		OverallStatus:      status,
		Notes:              strings.TrimSpace(dto.Notes),
	}
	if err := uc.repo.CreateLiquidSugarCoolingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan monitoring pendinginan (MPN)")
	}
	return item, nil
}

func (uc *qcUseCase) GetLiquidSugarCoolingLogByID(ctx context.Context, id uuid.UUID) (*domain.LiquidSugarCoolingLog, error) {
	item, err := uc.repo.GetLiquidSugarCoolingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring pendinginan (MPN) tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListLiquidSugarCoolingLogs(ctx context.Context, month string, batchNo string) ([]domain.LiquidSugarCoolingLog, error) {
	list, err := uc.repo.ListLiquidSugarCoolingLogs(ctx, month, batchNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar monitoring pendinginan")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateLiquidSugarCoolingLog(ctx context.Context, id uuid.UUID, dto UpdateCoolingLogDTO) (*domain.LiquidSugarCoolingLog, error) {
	item, err := uc.repo.GetLiquidSugarCoolingLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring pendinginan (MPN) tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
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
	if dto.BatchNo != "" {
		item.BatchNo = strings.TrimSpace(dto.BatchNo)
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductName != "" {
		item.ProductName = strings.TrimSpace(dto.ProductName)
	}
	if dto.CoolingStartTime != "" {
		item.CoolingStartTime = strings.TrimSpace(dto.CoolingStartTime)
	}
	if dto.CoolingEndTime != "" {
		item.CoolingEndTime = strings.TrimSpace(dto.CoolingEndTime)
	}
	if dto.InitialTemp != nil {
		item.InitialTemp = *dto.InitialTemp
	}
	if dto.FinalTemp != nil {
		item.FinalTemp = *dto.FinalTemp
	}
	if dto.AmbientTemp != nil {
		item.AmbientTemp = *dto.AmbientTemp
	}
	if dto.TargetTempMax != nil {
		item.TargetTempMax = *dto.TargetTempMax
	}
	item.IsTempStandardMet = item.FinalTemp <= item.TargetTempMax
	if dto.PICName != "" {
		item.PICName = strings.TrimSpace(dto.PICName)
	}
	if dto.QCVerifierName != "" {
		item.QCVerifierName = strings.TrimSpace(dto.QCVerifierName)
	}
	if dto.QAVerifiedBy != "" {
		item.QAVerifiedBy = strings.TrimSpace(dto.QAVerifiedBy)
	}
	if dto.QAVerifiedDate != "" {
		item.QAVerifiedDate = strings.TrimSpace(dto.QAVerifiedDate)
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else if item.IsTempStandardMet {
		item.OverallStatus = "passed"
	} else {
		item.OverallStatus = "action_required"
	}
	if dto.Notes != "" {
		item.Notes = strings.TrimSpace(dto.Notes)
	}
	if err := uc.repo.UpdateLiquidSugarCoolingLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui monitoring pendinginan")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteLiquidSugarCoolingLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetLiquidSugarCoolingLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteLiquidSugarCoolingLog(ctx, id)
}

// ─── Drum Closure UseCase ─────────────────────────────────────────────────────

func (uc *qcUseCase) CreateDrumClosureLog(ctx context.Context, dto CreateDrumClosureLogDTO) (*domain.DrumClosureMonitoringLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" || strings.TrimSpace(dto.BatchNo) == "" || strings.TrimSpace(dto.DrumNo) == "" {
		return nil, apperrors.NewBadRequest("Tanggal, batch, dan nomor drum wajib diisi")
	}
	if strings.TrimSpace(dto.ClosureTime) == "" || strings.TrimSpace(dto.PICName) == "" {
		return nil, apperrors.NewBadRequest("Jam penutupan drum dan nama PIC wajib diisi")
	}
	docNo, err := docseq.Next(ctx, uc.repo, "MPD", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen penutupan drum")
	}
	sealIntact := boolOrDefault(dto.IsSealIntact, true)
	cleanDry := boolOrDefault(dto.IsCleanDry, true)
	labelMatch := boolOrDefault(dto.IsLabelMatched, true)
	status := strings.TrimSpace(dto.OverallStatus)
	if status == "" {
		if sealIntact && cleanDry && labelMatch {
			status = "passed"
		} else {
			status = "action_required"
		}
	}
	pkgType := strings.TrimSpace(dto.PackagingType)
	if pkgType == "" {
		pkgType = "Drum Food Grade"
	}
	productName := strings.TrimSpace(dto.ProductName)
	if productName == "" {
		productName = "Gula Cair"
	}
	item := &domain.DrumClosureMonitoringLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:       "QC-052-MPD",
		RevisionCode:       "00",
		CheckMonth:         monthFromDate(dto.CheckMonth, dto.CheckDate),
		CheckDate:          dto.CheckDate,
		BatchNo:            strings.TrimSpace(dto.BatchNo),
		ProductionOrderID:  dto.ProductionOrderID,
		ProductName:        productName,
		DrumNo:             strings.TrimSpace(dto.DrumNo),
		PackagingType:      pkgType,
		ClosureTime:        strings.TrimSpace(dto.ClosureTime),
		SealNo:             strings.TrimSpace(dto.SealNo),
		TempAtClosure:      dto.TempAtClosure,
		IsSealIntact:       sealIntact,
		IsCleanDry:         cleanDry,
		IsLabelMatched:     labelMatch,
		PICName:            strings.TrimSpace(dto.PICName),
		QCVerifierName:     strings.TrimSpace(dto.QCVerifierName),
		QAVerifiedBy:       strings.TrimSpace(dto.QAVerifiedBy),
		QAVerifiedDate:     strings.TrimSpace(dto.QAVerifiedDate),
		OverallStatus:      status,
		Notes:              strings.TrimSpace(dto.Notes),
	}
	if err := uc.repo.CreateDrumClosureLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan monitoring penutupan drum")
	}
	return item, nil
}

func (uc *qcUseCase) GetDrumClosureLogByID(ctx context.Context, id uuid.UUID) (*domain.DrumClosureMonitoringLog, error) {
	item, err := uc.repo.GetDrumClosureLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring penutupan drum tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListDrumClosureLogs(ctx context.Context, month string, batchNo string) ([]domain.DrumClosureMonitoringLog, error) {
	list, err := uc.repo.ListDrumClosureLogs(ctx, month, batchNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar monitoring penutupan drum")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateDrumClosureLog(ctx context.Context, id uuid.UUID, dto UpdateDrumClosureLogDTO) (*domain.DrumClosureMonitoringLog, error) {
	item, err := uc.repo.GetDrumClosureLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Data monitoring penutupan drum tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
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
	if dto.BatchNo != "" {
		item.BatchNo = strings.TrimSpace(dto.BatchNo)
	}
	if dto.ProductionOrderID != nil {
		item.ProductionOrderID = dto.ProductionOrderID
	}
	if dto.ProductName != "" {
		item.ProductName = strings.TrimSpace(dto.ProductName)
	}
	if dto.DrumNo != "" {
		item.DrumNo = strings.TrimSpace(dto.DrumNo)
	}
	if dto.PackagingType != "" {
		item.PackagingType = strings.TrimSpace(dto.PackagingType)
	}
	if dto.ClosureTime != "" {
		item.ClosureTime = strings.TrimSpace(dto.ClosureTime)
	}
	if dto.SealNo != "" {
		item.SealNo = strings.TrimSpace(dto.SealNo)
	}
	if dto.TempAtClosure != nil {
		item.TempAtClosure = *dto.TempAtClosure
	}
	if dto.IsSealIntact != nil {
		item.IsSealIntact = *dto.IsSealIntact
	}
	if dto.IsCleanDry != nil {
		item.IsCleanDry = *dto.IsCleanDry
	}
	if dto.IsLabelMatched != nil {
		item.IsLabelMatched = *dto.IsLabelMatched
	}
	if dto.PICName != "" {
		item.PICName = strings.TrimSpace(dto.PICName)
	}
	if dto.QCVerifierName != "" {
		item.QCVerifierName = strings.TrimSpace(dto.QCVerifierName)
	}
	if dto.QAVerifiedBy != "" {
		item.QAVerifiedBy = strings.TrimSpace(dto.QAVerifiedBy)
	}
	if dto.QAVerifiedDate != "" {
		item.QAVerifiedDate = strings.TrimSpace(dto.QAVerifiedDate)
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else if item.IsSealIntact && item.IsCleanDry && item.IsLabelMatched {
		item.OverallStatus = "passed"
	} else {
		item.OverallStatus = "action_required"
	}
	if dto.Notes != "" {
		item.Notes = strings.TrimSpace(dto.Notes)
	}
	if err := uc.repo.UpdateDrumClosureLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui monitoring penutupan drum")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteDrumClosureLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetDrumClosureLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteDrumClosureLog(ctx, id)
}

// ─── CPA: Equipment Cleaning UseCase ─────────────────────────────────────────

func (uc *qcUseCase) CreateEquipmentCleaningLog(ctx context.Context, dto CreateEquipmentCleaningDTO) (*domain.EquipmentCleaningLog, error) {
	if strings.TrimSpace(dto.CheckDate) == "" || strings.TrimSpace(dto.Room) == "" || strings.TrimSpace(dto.EquipmentName) == "" {
		return nil, apperrors.NewBadRequest("Tanggal, ruangan, dan nama alat wajib diisi")
	}
	if strings.TrimSpace(dto.StartTime) == "" || strings.TrimSpace(dto.EndTime) == "" || strings.TrimSpace(dto.OperatorName) == "" {
		return nil, apperrors.NewBadRequest("Waktu mulai, selesai, dan operator wajib diisi")
	}
	docNo, err := docseq.Next(ctx, uc.repo, "CPA", dto.CheckDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen CPA")
	}
	cleanType := strings.TrimSpace(dto.CleaningType)
	if cleanType == "" {
		cleanType = "harian"
	}
	verified := boolOrDefault(dto.IsCleanVerified, true)
	status := strings.TrimSpace(dto.OverallStatus)
	if status == "" {
		if verified {
			status = "passed"
		} else {
			status = "re_clean"
		}
	}
	item := &domain.EquipmentCleaningLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		DocumentCode:       "PRO-008-CPA",
		RevisionCode:       "00",
		CheckMonth:         monthFromDate(dto.CheckMonth, dto.CheckDate),
		CheckDate:          dto.CheckDate,
		Room:               strings.TrimSpace(dto.Room),
		EquipmentName:      strings.TrimSpace(dto.EquipmentName),
		MachineNo:          strings.TrimSpace(dto.MachineNo),
		CleaningType:       cleanType,
		CleaningMethod:     strings.TrimSpace(dto.CleaningMethod),
		SanitizerUsed:      strings.TrimSpace(dto.SanitizerUsed),
		StartTime:          strings.TrimSpace(dto.StartTime),
		EndTime:            strings.TrimSpace(dto.EndTime),
		PreCleanCondition:  strings.TrimSpace(dto.PreCleanCondition),
		PostCleanCondition: strings.TrimSpace(dto.PostCleanCondition),
		IsCleanVerified:    verified,
		OperatorName:       strings.TrimSpace(dto.OperatorName),
		QCVerifierName:     strings.TrimSpace(dto.QCVerifierName),
		QAVerifiedBy:       strings.TrimSpace(dto.QAVerifiedBy),
		QAVerifiedDate:     strings.TrimSpace(dto.QAVerifiedDate),
		OverallStatus:      status,
		Notes:              strings.TrimSpace(dto.Notes),
	}
	if err := uc.repo.CreateEquipmentCleaningLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan catatan pembersihan alat (CPA)")
	}
	return item, nil
}

func (uc *qcUseCase) GetEquipmentCleaningLogByID(ctx context.Context, id uuid.UUID) (*domain.EquipmentCleaningLog, error) {
	item, err := uc.repo.GetEquipmentCleaningLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Catatan pembersihan alat (CPA) tidak ditemukan")
	}
	return item, nil
}

func (uc *qcUseCase) ListEquipmentCleaningLogs(ctx context.Context, month string, room string, equipmentName string) ([]domain.EquipmentCleaningLog, error) {
	list, err := uc.repo.ListEquipmentCleaningLogs(ctx, month, room, equipmentName)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat catatan pembersihan alat (CPA)")
	}
	return list, nil
}

func (uc *qcUseCase) UpdateEquipmentCleaningLog(ctx context.Context, id uuid.UUID, dto UpdateEquipmentCleaningDTO) (*domain.EquipmentCleaningLog, error) {
	item, err := uc.repo.GetEquipmentCleaningLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Catatan pembersihan alat (CPA) tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, item.DocumentStatus); err != nil {
		return nil, err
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
		item.Room = strings.TrimSpace(dto.Room)
	}
	if dto.EquipmentName != "" {
		item.EquipmentName = strings.TrimSpace(dto.EquipmentName)
	}
	if dto.MachineNo != "" {
		item.MachineNo = strings.TrimSpace(dto.MachineNo)
	}
	if dto.CleaningType != "" {
		item.CleaningType = strings.TrimSpace(dto.CleaningType)
	}
	if dto.CleaningMethod != "" {
		item.CleaningMethod = strings.TrimSpace(dto.CleaningMethod)
	}
	if dto.SanitizerUsed != "" {
		item.SanitizerUsed = strings.TrimSpace(dto.SanitizerUsed)
	}
	if dto.StartTime != "" {
		item.StartTime = strings.TrimSpace(dto.StartTime)
	}
	if dto.EndTime != "" {
		item.EndTime = strings.TrimSpace(dto.EndTime)
	}
	if dto.PreCleanCondition != "" {
		item.PreCleanCondition = strings.TrimSpace(dto.PreCleanCondition)
	}
	if dto.PostCleanCondition != "" {
		item.PostCleanCondition = strings.TrimSpace(dto.PostCleanCondition)
	}
	if dto.IsCleanVerified != nil {
		item.IsCleanVerified = *dto.IsCleanVerified
	}
	if dto.OperatorName != "" {
		item.OperatorName = strings.TrimSpace(dto.OperatorName)
	}
	if dto.QCVerifierName != "" {
		item.QCVerifierName = strings.TrimSpace(dto.QCVerifierName)
	}
	if dto.QAVerifiedBy != "" {
		item.QAVerifiedBy = strings.TrimSpace(dto.QAVerifiedBy)
	}
	if dto.QAVerifiedDate != "" {
		item.QAVerifiedDate = strings.TrimSpace(dto.QAVerifiedDate)
	}
	if dto.OverallStatus != "" {
		item.OverallStatus = dto.OverallStatus
	} else if item.IsCleanVerified {
		item.OverallStatus = "passed"
	} else {
		item.OverallStatus = "re_clean"
	}
	if dto.Notes != "" {
		item.Notes = strings.TrimSpace(dto.Notes)
	}
	if err := uc.repo.UpdateEquipmentCleaningLog(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui catatan pembersihan alat (CPA)")
	}
	return item, nil
}

func (uc *qcUseCase) DeleteEquipmentCleaningLog(ctx context.Context, id uuid.UUID) error {
	if existing, err := uc.repo.GetEquipmentCleaningLogByID(ctx, id); err == nil && existing != nil {
		if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
			return err
		}
	}
	return uc.repo.DeleteEquipmentCleaningLog(ctx, id)
}
