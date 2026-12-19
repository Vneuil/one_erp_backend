package application

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// PostQCDocument transitions any QC operational document from draft to posted,
// stamping PostedAt and PostedBy from the authenticated actor context.
func (uc *qcUseCase) PostQCDocument(ctx context.Context, docType string, id uuid.UUID) (any, error) {
	actorName := actor.DisplayNameFrom(ctx)
	alreadyPostedErr := func() error {
		return apperrors.NewConflict("Dokumen sudah berstatus final (posted)")
	}

	switch docType {
	case "hygiene":
		item, err := uc.repo.GetHygieneCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan personal hygiene (CPH) tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateHygieneCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "preop":
		item, err := uc.repo.GetPreOpCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Checklist sarana pra-operasi (SSO) tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdatePreOpCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "packaging":
		item, err := uc.repo.GetPackagingCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Pemeriksaan kemasan tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdatePackagingCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		res := mapPackagingCheckToDTO(item)
		return &res, nil

	case "armada":
		item, err := uc.repo.GetArmadaCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Checklist armada tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateArmadaCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		res := mapArmadaCheckToDTO(item)
		return &res, nil

	case "incoming":
		item, err := uc.repo.GetIncomingCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pemeriksaan barang datang tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateIncomingCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		res := mapIncomingCheckToDTO(item)
		return &res, nil

	case "mna":
		item, err := uc.repo.GetSievingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring proses ayak tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateSievingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cmt":
		if uc.approvalUC != nil {
			if hasWF, wfErr := uc.approvalUC.HasActiveWorkflow(ctx, MagnetTrapLogDocumentType); wfErr == nil && hasWF {
				return nil, apperrors.NewConflict("Dokumen CMT memiliki Hierarki Approval aktif. Gunakan tombol Submit untuk alur monitoring dan persetujuan.")
			}
		}
		item, err := uc.repo.GetMagnetTrapLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data pemakaian magnet trap tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateMagnetTrapLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mnm":
		item, err := uc.repo.GetMeshBoltLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring mur & baut tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateMeshBoltLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mno":
		item, err := uc.repo.GetOvenLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring oven tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if resolved := resolveNonPlaceholderName(item.PICName, "Operator Oven", item.CreatedBy); resolved != "" {
			item.PICName = resolved
		}
		item.QCVerifierName = resolveNonPlaceholderName(item.QCVerifierName, "Staff QC", actorName)
		if err := uc.repo.UpdateOvenLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mnj":
		item, err := uc.repo.GetNeedleLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Log monitoring jarum tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateNeedleLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mng":
		item, err := uc.repo.GetScissorLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Log monitoring gunting tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateScissorLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cpp":
		item, err := uc.repo.GetMetalCleaningLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pembersihan metal detector tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateMetalCleaningLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "vmd":
		item, err := uc.repo.GetMetalVerificationLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Verifikasi metal detector tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateMetalVerificationLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "pjd":
		item, err := uc.repo.GetFinishedGoodsLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Pemeriksaan produk jadi tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateFinishedGoodsLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "plk":
		item, err := uc.repo.GetPackagingLabelCheckByID(ctx, id)
		if err != nil {
			return nil, wrapPLKCCOError(err, "Laporan pemeriksaan label kemasan (PLK) tidak ditemukan.", "gagal memuat laporan PLK")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdatePackagingLabelCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cco":
		item, err := uc.repo.GetContainerChecklistByID(ctx, id)
		if err != nil {
			return nil, wrapPLKCCOError(err, "Checklist kontainer (CCO) tidak ditemukan.", "gagal memuat checklist container CCO")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateContainerChecklist(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "brontol":
		item, err := uc.repo.GetBrontolReportByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Laporan brontol tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateBrontolReport(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "return":
		item, err := uc.repo.GetRejectReturnReportByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Laporan retur tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateRejectReturnReport(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mpb":
		item, err := uc.repo.GetBrontolBladeLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring bilah pisau tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateBrontolBladeLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "filter_mesh":
		item, err := uc.repo.GetFilterMeshLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring proses penyaringan tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateFilterMeshLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mss":
		item, err := uc.repo.GetSterilizationTempLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring suhu sterilisasi tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateSterilizationTempLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "pvk":
		item, err := uc.repo.GetLiquidPackagingVisualCheckByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data pengecekan visual kemasan tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateLiquidPackagingVisualCheck(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mnc":
		item, err := uc.repo.GetLiquidSugarProcessingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring pengolahan gula cair tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateLiquidSugarProcessingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "pjc":
		item, err := uc.repo.GetLiquidSugarFinishedGoodsLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data pemeriksaan produk jadi gula cair tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateLiquidSugarFinishedGoodsLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "vhc":
		item, err := uc.repo.GetLiquidSugarWashVerificationByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data verifikasi hasil cuci tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateLiquidSugarWashVerification(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "mpn":
		item, err := uc.repo.GetLiquidSugarCoolingLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring pendinginan MPN tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateLiquidSugarCoolingLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "drum_closure":
		item, err := uc.repo.GetDrumClosureLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Data monitoring penutupan drum tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateDrumClosureLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	case "cpa":
		item, err := uc.repo.GetEquipmentCleaningLogByID(ctx, id)
		if err != nil {
			return nil, apperrors.NewNotFound("Catatan pembersihan alat CPA tidak ditemukan")
		}
		if item.IsPosted() {
			return nil, alreadyPostedErr()
		}
		item.MarkPosted(actorName)
		if err := uc.repo.UpdateEquipmentCleaningLog(ctx, item); err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return item, nil

	default:
		return nil, apperrors.NewBadRequest("Tipe dokumen QC tidak dikenal: " + docType)
	}
}
