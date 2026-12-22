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

const MagnetTrapMonthlyDocumentType = "qc_magnet_trap_monthly"

type magnetTrapMonthlyStats struct {
	totalLogs       int
	monitoredLogs   int
	pendingLogs     int
	rejectedLogs    int
	warningLogs     int
	minGauss        float64
	avgGauss        float64
	maxGauss        float64
	approvedLogs    []domain.MagnetTrapLog
	unmonitoredLogs []UnmonitoredLogSummaryDTO
	allLogs         []domain.MagnetTrapLog
}

func computeMagnetTrapMonthlyStats(logs []domain.MagnetTrapLog, currentVerificationID uuid.UUID) magnetTrapMonthlyStats {
	stats := magnetTrapMonthlyStats{}
	var sumAvg float64
	var gaussCount int

	for i := range logs {
		ensureMagnetTrapGaussPoints(&logs[i])
		l := logs[i]

		// Exclude logs already covered by a DIFFERENT monthly verification
		// (e.g. an earlier approved recap); they belong to that recap, not this one.
		if l.MonthlyVerificationID != nil && *l.MonthlyVerificationID != uuid.Nil && *l.MonthlyVerificationID != currentVerificationID {
			continue
		}
		stats.totalLogs++
		stats.allLogs = append(stats.allLogs, l)

		isApproved := strings.EqualFold(l.ApprovalStatus, "approved") || strings.EqualFold(l.DocumentStatus, types.DocStatusPosted)
		if isApproved {
			stats.monitoredLogs++
			stats.approvedLogs = append(stats.approvedLogs, l)
		} else {
			switch strings.ToLower(l.ApprovalStatus) {
			case "rejected":
				stats.rejectedLogs++
			default:
				stats.pendingLogs++
			}
			statusLabel := l.ApprovalStatus
			if statusLabel == "" {
				statusLabel = "draft"
			}
			stats.unmonitoredLogs = append(stats.unmonitoredLogs, UnmonitoredLogSummaryDTO{
				ID:             l.ID,
				DocumentNo:     l.DocumentNo,
				CheckDate:      l.CheckDate,
				Room:           l.Room,
				MachineNo:      l.MachineNo,
				ApprovalStatus: statusLabel,
				PICName:        l.PICName,
			})
		}

		if !l.IsPowerSufficient || l.OverallStatus == "warning" {
			stats.warningLogs++
		}

		if isApproved {
			if gaussCount == 0 || l.GaussAverage < stats.minGauss {
				stats.minGauss = l.GaussAverage
			}
			if gaussCount == 0 || l.GaussAverage > stats.maxGauss {
				stats.maxGauss = l.GaussAverage
			}
			sumAvg += l.GaussAverage
			gaussCount++
		}
	}

	if gaussCount > 0 {
		stats.avgGauss = math.Round((sumAvg/float64(gaussCount))*100) / 100
	}
	return stats
}

func scopesOverlap(a, b string) bool {
	na := strings.ToLower(strings.TrimSpace(a))
	nb := strings.ToLower(strings.TrimSpace(b))
	if na == "" || nb == "" {
		return true
	}
	return na == nb
}

func (uc *qcUseCase) PreviewMagnetTrapMonthlyVerification(ctx context.Context, month string, room string, machineNo string) (*MagnetTrapMonthlyPreviewDTO, error) {
	cleanMonth := strings.TrimSpace(month)
	if cleanMonth == "" {
		return nil, apperrors.NewBadRequest("Periode bulan (YYYY-MM) wajib diisi")
	}
	logs, err := uc.repo.ListMagnetTrapLogs(ctx, cleanMonth, strings.TrimSpace(room), strings.TrimSpace(machineNo))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat log magnet trap untuk periode bulanan")
	}
	stats := computeMagnetTrapMonthlyStats(logs, uuid.Nil)
	return &MagnetTrapMonthlyPreviewDTO{
		CheckMonth:      cleanMonth,
		Room:            strings.TrimSpace(room),
		MachineNo:       strings.TrimSpace(machineNo),
		TotalLogs:       stats.totalLogs,
		MonitoredLogs:   stats.monitoredLogs,
		PendingLogs:     stats.pendingLogs,
		RejectedLogs:    stats.rejectedLogs,
		WarningLogs:     stats.warningLogs,
		MinGauss:        stats.minGauss,
		AvgGauss:        stats.avgGauss,
		MaxGauss:        stats.maxGauss,
		UnmonitoredLogs: stats.unmonitoredLogs,
		Logs:            stats.allLogs,
	}, nil
}

func (uc *qcUseCase) CreateMagnetTrapMonthlyVerification(ctx context.Context, dto CreateMagnetTrapMonthlyDTO) (*MagnetTrapMonthlyDetailDTO, error) {
	month := strings.TrimSpace(dto.CheckMonth)
	if len(month) != 7 {
		return nil, apperrors.NewBadRequest("Format bulan wajib YYYY-MM")
	}
	room := strings.TrimSpace(dto.Room)
	machineNo := strings.TrimSpace(dto.MachineNo)

	existing, err := uc.repo.ListMagnetTrapMonthlyVerifications(ctx, month, "", "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa rekap bulanan yang sudah ada")
	}
	for _, e := range existing {
		if e.ApprovalStatus == "rejected" {
			continue
		}
		// An approved recap is final and does not block a supplementary recap:
		// logs it already covers are excluded from the new one. If no uncovered
		// logs remain, the "no data" check below rejects the request.
		if e.ApprovalStatus == "approved" || e.IsPosted() {
			continue
		}
		if scopesOverlap(e.Room, room) && scopesOverlap(e.MachineNo, machineNo) {
			scopeText := "Semua Ruangan"
			if e.Room != "" {
				scopeText = e.Room
			}
			return nil, apperrors.NewConflict(fmt.Sprintf(
				"Sudah ada rekap verifikasi bulanan aktif (%s • %s) untuk periode %s. Selesaikan rekap tersebut (ajukan atau hapus draft), atau tolak (reject) terlebih dahulu jika ingin membuat ulang.",
				e.DocumentNo, scopeText, month,
			))
		}
	}

	logs, err := uc.repo.ListMagnetTrapLogs(ctx, month, room, machineNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data magnet trap")
	}
	stats := computeMagnetTrapMonthlyStats(logs, uuid.Nil)
	if stats.totalLogs == 0 {
		if len(logs) > 0 {
			return nil, apperrors.NewConflict("Semua catatan magnet trap pada periode dan cakupan ini sudah tercakup dalam rekap bulanan yang terverifikasi")
		}
		return nil, apperrors.NewBadRequest("Tidak ada data pengukuran magnet trap pada periode dan cakupan yang dipilih")
	}

	docNo, err := docseq.Next(ctx, uc.repo, "CMT-VER", month+"-01")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen verifikasi bulanan")
	}

	v := &domain.MagnetTrapMonthlyVerification{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		CheckMonth:         month,
		Room:               room,
		MachineNo:          machineNo,
		TotalLogs:          stats.totalLogs,
		MonitoredLogs:      stats.monitoredLogs,
		PendingLogs:        stats.pendingLogs,
		RejectedLogs:       stats.rejectedLogs,
		WarningLogs:        stats.warningLogs,
		MinGauss:           stats.minGauss,
		AvgGauss:           stats.avgGauss,
		MaxGauss:           stats.maxGauss,
		ApprovalStatus:     "draft",
		PreparedBy:         actor.DisplayNameFrom(ctx),
		PreparedByEmail:    actor.EmailFrom(ctx),
		Notes:              strings.TrimSpace(dto.Notes),
	}

	if err := uc.repo.CreateMagnetTrapMonthlyVerification(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan draft verifikasi bulanan")
	}

	return &MagnetTrapMonthlyDetailDTO{
		Verification:    v,
		Logs:            stats.allLogs,
		UnmonitoredLogs: stats.unmonitoredLogs,
	}, nil
}

func (uc *qcUseCase) ListMagnetTrapMonthlyVerifications(ctx context.Context, month string, room string, status string) ([]domain.MagnetTrapMonthlyVerification, error) {
	items, err := uc.repo.ListMagnetTrapMonthlyVerifications(ctx, month, room, status)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar verifikasi bulanan magnet trap")
	}
	return items, nil
}

func (uc *qcUseCase) GetMagnetTrapMonthlyVerificationByID(ctx context.Context, id uuid.UUID) (*MagnetTrapMonthlyDetailDTO, error) {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}

	var logs []domain.MagnetTrapLog
	var unmonitored []UnmonitoredLogSummaryDTO
	if v.ApprovalStatus == "pending_approval" || v.ApprovalStatus == "approved" {
		logs, err = uc.repo.ListMagnetTrapLogsByMonthlyVerificationID(ctx, v.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal mengambil log terkait verifikasi bulanan")
		}
		for i := range logs {
			ensureMagnetTrapGaussPoints(&logs[i])
		}
	} else {
		logs, err = uc.repo.ListMagnetTrapLogs(ctx, v.CheckMonth, v.Room, v.MachineNo)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal mengambil log magnet trap periode ini")
		}
		stats := computeMagnetTrapMonthlyStats(logs, v.ID)
		logs = stats.allLogs
		unmonitored = stats.unmonitoredLogs
	}

	return &MagnetTrapMonthlyDetailDTO{
		Verification:    v,
		Logs:            logs,
		UnmonitoredLogs: unmonitored,
	}, nil
}

func (uc *qcUseCase) UpdateMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID, dto UpdateMagnetTrapMonthlyDTO) (*MagnetTrapMonthlyDetailDTO, error) {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, v.DocumentStatus); err != nil {
		return nil, err
	}
	if v.ApprovalStatus == "pending_approval" && !doclock.CanOverrideFinal(ctx) {
		return nil, apperrors.NewConflict("Rekap bulanan sedang dalam proses persetujuan dan tidak dapat diubah")
	}

	logs, err := uc.repo.ListMagnetTrapLogs(ctx, v.CheckMonth, v.Room, v.MachineNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menghitung ulang log magnet trap")
	}
	stats := computeMagnetTrapMonthlyStats(logs, v.ID)
	v.TotalLogs = stats.totalLogs
	v.MonitoredLogs = stats.monitoredLogs
	v.PendingLogs = stats.pendingLogs
	v.RejectedLogs = stats.rejectedLogs
	v.WarningLogs = stats.warningLogs
	v.MinGauss = stats.minGauss
	v.AvgGauss = stats.avgGauss
	v.MaxGauss = stats.maxGauss
	if strings.TrimSpace(dto.Notes) != "" {
		v.Notes = strings.TrimSpace(dto.Notes)
	}
	if strings.EqualFold(v.ApprovalStatus, "rejected") {
		v.ApprovalStatus = "revised"
		v.RejectionReason = ""
	}

	if err := uc.repo.UpdateMagnetTrapMonthlyVerification(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui rekap verifikasi bulanan")
	}

	return &MagnetTrapMonthlyDetailDTO{
		Verification:    v,
		Logs:            stats.allLogs,
		UnmonitoredLogs: stats.unmonitoredLogs,
	}, nil
}

func (uc *qcUseCase) DeleteMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID) error {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, v.DocumentStatus); err != nil {
		return err
	}
	if v.ApprovalStatus == "pending_approval" && !doclock.CanOverrideFinal(ctx) {
		return apperrors.NewConflict("Rekap bulanan sedang dalam proses persetujuan dan tidak dapat dihapus")
	}
	_ = uc.repo.UnlinkMagnetTrapLogsFromMonthlyVerification(ctx, id)
	return uc.repo.DeleteMagnetTrapMonthlyVerification(ctx, id)
}

func (uc *qcUseCase) SubmitMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID, dto SubmitMagnetTrapMonthlyDTO) (*SubmitMagnetTrapMonthlyResultDTO, error) {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}
	if v.ApprovalStatus == "pending_approval" {
		return nil, apperrors.NewConflict("Rekap verifikasi bulanan sudah diajukan dan menunggu persetujuan")
	}
	if v.ApprovalStatus == "approved" || v.IsPosted() {
		return nil, apperrors.NewConflict("Rekap verifikasi bulanan sudah terverifikasi")
	}
	if v.ApprovalStatus != "draft" && v.ApprovalStatus != "revised" && v.ApprovalStatus != "rejected" && v.ApprovalStatus != "" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Rekap bulanan berstatus %s tidak dapat diajukan ulang", v.ApprovalStatus))
	}

	logs, err := uc.repo.ListMagnetTrapLogs(ctx, v.CheckMonth, v.Room, v.MachineNo)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa log harian magnet trap")
	}
	stats := computeMagnetTrapMonthlyStats(logs, v.ID)

	// Hybrid Option A -> Warning -> Option B:
	// First check completeness (Option A). If there are unmonitored logs and caller
	// hasn't confirmed AllowIncompleteLogs, return structured warning confirmation.
	if len(stats.unmonitoredLogs) > 0 && !dto.AllowIncompleteLogs {
		return &SubmitMagnetTrapMonthlyResultDTO{
			RequiresConfirmation: true,
			WarningMessage: fmt.Sprintf(
				"Masih terdapat %d catatan pengukuran magnet pada bulan %s yang belum selesai dimonitor/disetujui QC.",
				len(stats.unmonitoredLogs), v.CheckMonth,
			),
			MonitoredCount:   len(stats.approvedLogs),
			UnmonitoredCount: len(stats.unmonitoredLogs),
			UnmonitoredLogs:  stats.unmonitoredLogs,
			Verification:     v,
		}, nil
	}

	if len(stats.approvedLogs) == 0 {
		return nil, apperrors.NewBadRequest("Belum ada catatan pengukuran magnet yang selesai dimonitor untuk diverifikasi pada periode ini")
	}

	// Proceed (either all monitored, or user confirmed Option B via AllowIncompleteLogs=true)
	unmonitoredDocNos := make([]string, 0, len(stats.unmonitoredLogs))
	approvedIDs := make([]uuid.UUID, 0, len(stats.approvedLogs))
	for _, u := range stats.unmonitoredLogs {
		unmonitoredDocNos = append(unmonitoredDocNos, u.DocumentNo)
	}
	for _, a := range stats.approvedLogs {
		approvedIDs = append(approvedIDs, a.ID)
	}

	now := time.Now()
	actorName := actor.DisplayNameFrom(ctx)
	if actorName == "" {
		actorName = v.PreparedBy
	}
	actorEmail := actor.EmailFrom(ctx)
	uid := actor.UserIDFrom(ctx)
	var requesterID *uuid.UUID
	if uid != uuid.Nil {
		requesterID = &uid
	}

	v.TotalLogs = stats.totalLogs
	v.MonitoredLogs = stats.monitoredLogs
	v.PendingLogs = stats.pendingLogs
	v.RejectedLogs = stats.rejectedLogs
	v.WarningLogs = stats.warningLogs
	v.MinGauss = stats.minGauss
	v.AvgGauss = stats.avgGauss
	v.MaxGauss = stats.maxGauss
	v.SubmittedWithWarning = len(stats.unmonitoredLogs) > 0
	v.UnmonitoredCount = len(stats.unmonitoredLogs)
	v.UnmonitoredDocNos = unmonitoredDocNos
	v.PreparedBy = actorName
	v.PreparedByEmail = actorEmail
	v.SubmittedAt = &now
	v.RejectionReason = ""
	if strings.TrimSpace(dto.Notes) != "" {
		v.Notes = strings.TrimSpace(dto.Notes)
	}

	if err := uc.repo.LinkMagnetTrapLogsToMonthlyVerification(ctx, approvedIDs, &v.ID); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menautkan log magnet trap ke rekap bulanan")
	}

	scopeLabel := "Semua Ruangan"
	if v.Room != "" {
		scopeLabel = v.Room
	}
	warningSuffix := ""
	if v.SubmittedWithWarning {
		warningSuffix = fmt.Sprintf(" (%d belum termonitor)", v.UnmonitoredCount)
	}
	summary := fmt.Sprintf("Periode %s • %s • %d/%d log termonitor%s", v.CheckMonth, scopeLabel, v.MonitoredLogs, v.TotalLogs, warningSuffix)

	var reqResp interface{}
	requiresApproval := false
	if uc.approvalUC != nil {
		submitRes, subErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   MagnetTrapMonthlyDocumentType,
			DocumentID:     v.ID,
			DocumentNumber: v.DocumentNo,
			Amount:         0,
			Summary:        summary,
			RequesterID:    requesterID,
			RequesterName:  actorName,
			RequesterEmail: actorEmail,
		})
		if subErr != nil {
			_ = uc.repo.UnlinkMagnetTrapLogsFromMonthlyVerification(ctx, v.ID)
			return nil, subErr
		}
		if submitRes != nil && submitRes.RequiresApproval {
			requiresApproval = true
			reqResp = submitRes.Request
		}
	}

	if requiresApproval {
		v.ApprovalStatus = "pending_approval"
		if err := uc.repo.UpdateMagnetTrapMonthlyVerification(ctx, v); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menyimpan status verifikasi bulanan")
		}
	} else {
		if err := uc.repo.UpdateMagnetTrapMonthlyVerification(ctx, v); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menyimpan verifikasi bulanan")
		}
		if err := uc.FinalizeMagnetTrapMonthlyApproved(ctx, v.ID, actorName, ""); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memfinalisasi verifikasi bulanan")
		}
		if reloaded, rErr := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, v.ID); rErr == nil && reloaded != nil {
			v = reloaded
		}
	}

	return &SubmitMagnetTrapMonthlyResultDTO{
		RequiresConfirmation: false,
		MonitoredCount:       v.MonitoredLogs,
		UnmonitoredCount:     v.UnmonitoredCount,
		UnmonitoredLogs:      stats.unmonitoredLogs,
		Verification:         v,
		ApprovalRequest:      reqResp,
	}, nil
}

func (uc *qcUseCase) ApproveMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID, dto ApproveMagnetTrapMonthlyDTO) (*MagnetTrapMonthlyDetailDTO, error) {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}
	if v.ApprovalStatus != "pending_approval" {
		return nil, apperrors.NewConflict("Rekap verifikasi bulanan tidak dalam status menunggu persetujuan")
	}
	if uc.approvalUC == nil {
		return nil, apperrors.NewInternal(nil, "Approval engine belum terhubung")
	}
	req, err := uc.approvalUC.GetActiveRequestForDocument(ctx, MagnetTrapMonthlyDocumentType, id)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permintaan approval aktif tidak ditemukan untuk dokumen verifikasi bulanan")
	}

	if _, err := uc.approvalUC.ApproveStep(ctx, req.ID, approvalApp.ActOnStepDTO{
		ActorName: actor.DisplayNameFrom(ctx),
		ActorRole: primaryActorRole(ctx),
		Comments:  strings.TrimSpace(dto.Comments),
	}); err != nil {
		return nil, err
	}

	return uc.GetMagnetTrapMonthlyVerificationByID(ctx, id)
}

func (uc *qcUseCase) RejectMagnetTrapMonthlyVerification(ctx context.Context, id uuid.UUID, dto RejectQCApprovalDTO) (*MagnetTrapMonthlyDetailDTO, error) {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Dokumen verifikasi bulanan tidak ditemukan")
	}
	if v.ApprovalStatus != "pending_approval" {
		return nil, apperrors.NewConflict("Rekap verifikasi bulanan tidak dalam status menunggu persetujuan")
	}
	if uc.approvalUC == nil {
		return nil, apperrors.NewInternal(nil, "Approval engine belum terhubung")
	}
	req, err := uc.approvalUC.GetActiveRequestForDocument(ctx, MagnetTrapMonthlyDocumentType, id)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permintaan approval aktif tidak ditemukan untuk dokumen verifikasi bulanan")
	}

	if _, err := uc.approvalUC.RejectStep(ctx, req.ID, approvalApp.ActOnStepDTO{
		ActorName: actor.DisplayNameFrom(ctx),
		ActorRole: primaryActorRole(ctx),
		Comments:  strings.TrimSpace(dto.Comments),
	}); err != nil {
		return nil, err
	}

	return uc.GetMagnetTrapMonthlyVerificationByID(ctx, id)
}

func (uc *qcUseCase) FinalizeMagnetTrapMonthlyApproved(ctx context.Context, id uuid.UUID, actorName string, comments string) error {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now()
	resolvedActor := strings.TrimSpace(actorName)
	if resolvedActor == "" {
		resolvedActor = actor.DisplayNameFrom(ctx)
	}
	v.ApprovalStatus = "approved"
	v.VerifiedBy = resolvedActor
	v.VerifiedAt = &now
	v.RejectionReason = ""
	if strings.TrimSpace(comments) != "" {
		if v.Notes != "" {
			v.Notes = v.Notes + "\nCatatan Verifikasi: " + strings.TrimSpace(comments)
		} else {
			v.Notes = strings.TrimSpace(comments)
		}
	}
	v.MarkPosted(resolvedActor)
	if err := uc.repo.UpdateMagnetTrapMonthlyVerification(ctx, v); err != nil {
		return err
	}
	return uc.repo.BulkStampMagnetTrapQAVerified(ctx, v.ID, resolvedActor, now)
}

func (uc *qcUseCase) FinalizeMagnetTrapMonthlyRejected(ctx context.Context, id uuid.UUID, reason string, actorName string) error {
	v, err := uc.repo.GetMagnetTrapMonthlyVerificationByID(ctx, id)
	if err != nil {
		return err
	}
	v.ApprovalStatus = "rejected"
	v.RejectionReason = strings.TrimSpace(reason)
	v.DocumentStatus = types.DocStatusDraft
	v.PostedAt = nil
	v.PostedBy = ""
	if err := uc.repo.UpdateMagnetTrapMonthlyVerification(ctx, v); err != nil {
		return err
	}
	return uc.repo.UnlinkMagnetTrapLogsFromMonthlyVerification(ctx, v.ID)
}
