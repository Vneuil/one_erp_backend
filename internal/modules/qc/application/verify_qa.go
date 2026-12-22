package application

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// VerifyQADocument stamps QA verifier name and timestamp onto a QC document.
func (uc *qcUseCase) VerifyQADocument(ctx context.Context, docType string, id uuid.UUID) (any, error) {
	verifier := strings.TrimSpace(actor.DisplayNameFrom(ctx))
	now := time.Now()
	today := now.Format("2006-01-02")

	switch strings.ToLower(strings.TrimSpace(docType)) {
	case "hygiene", "cph":
		item, err := uc.repo.GetHygieneCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan hygiene CPH tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateHygieneCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "preop", "sso":
		item, err := uc.repo.GetPreOpCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Checklist SSO tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdatePreOpCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "packaging", "pbk":
		item, err := uc.repo.GetPackagingCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan kemasan PBK tidak ditemukan")
		}
		item.QAName = verifier
		item.QADate = &now
		if err := uc.repo.UpdatePackagingCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "armada", "cas":
		item, err := uc.repo.GetArmadaCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Checklist armada CAS tidak ditemukan")
		}
		item.QAName = verifier
		item.QADate = &now
		if err := uc.repo.UpdateArmadaCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "incoming", "pbd":
		item, err := uc.repo.GetIncomingCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan barang datang PBD tidak ditemukan")
		}
		item.QAName = verifier
		item.QADate = &now
		if err := uc.repo.UpdateIncomingCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "finished_goods", "pjd":
		item, err := uc.repo.GetFinishedGoodsLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Pemeriksaan produk jadi PJD tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateFinishedGoodsLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cpp", "metal_cleaning":
		item, err := uc.repo.GetMetalCleaningLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pemakaian & pembersihan alat CPP tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QCInspectorName = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateMetalCleaningLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "vmd", "metal_verification":
		item, err := uc.repo.GetMetalVerificationLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan verifikasi metal detector VMD tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateMetalVerificationLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "pvk":
		item, err := uc.repo.GetLiquidPackagingVisualCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Pengecekan visual kemasan gula cair PVK tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateLiquidPackagingVisualCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "filter_mesh", "mnp", "mmv":
		item, err := uc.repo.GetFilterMeshLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Monitoring filter mesh tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		if err := uc.repo.UpdateFilterMeshLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mnc":
		item, err := uc.repo.GetLiquidSugarProcessingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Monitoring pengolahan gula cair MNC tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		if err := uc.repo.UpdateLiquidSugarProcessingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "pjc":
		item, err := uc.repo.GetLiquidSugarFinishedGoodsLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Pemeriksaan produk jadi gula cair PJC tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateLiquidSugarFinishedGoodsLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "vhc":
		item, err := uc.repo.GetLiquidSugarWashVerificationByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Verifikasi hasil cuci VHC tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateLiquidSugarWashVerification(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mpn":
		item, err := uc.repo.GetLiquidSugarCoolingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Monitoring pendinginan MPN tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateLiquidSugarCoolingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "drum_closure", "mpd":
		item, err := uc.repo.GetDrumClosureLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Monitoring penutupan drum tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateDrumClosureLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cpa":
		item, err := uc.repo.GetEquipmentCleaningLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pembersihan alat CPA tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedDate = today
		if err := uc.repo.UpdateEquipmentCleaningLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cmt", "magnet_trap":
		item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pemakaian magnet trap CMT tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedAt = &now
		if item.ApprovalStatus == "qc_monitored" || item.ApprovalStatus == "pending_approval" {
			item.ApprovalStatus = "approved"
			item.MarkPosted(verifier)
		}
		if err := uc.repo.UpdateMagnetTrapLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mna", "sieving":
		item, err := uc.repo.GetSievingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan monitoring proses ayak MNA tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedAt = &now
		item.ApprovalStatus = "approved"
		item.MarkPosted(verifier)
		if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mnm", "mnb", "mbb", "mesh_bolt":
		item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan monitoring mur & baut MNM tidak ditemukan")
		}
		item.QAVerifiedBy = verifier
		item.QAVerifiedAt = &now
		item.ApprovalStatus = "approved"
		item.MarkPosted(verifier)
		if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	default:
		return nil, apperrors.NewBadRequest("Tipe dokumen untuk verifikasi QA tidak dikenal: " + docType)
	}
}
