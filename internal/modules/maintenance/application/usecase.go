// Package application holds the maintenance use cases.
package application

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/maintenance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UseCase struct{ db *gorm.DB }

func New(tenantDB *gorm.DB) *UseCase { return &UseCase{db: tenantDB} }

// RequestInput is the part of the form the requesting department fills in.
type RequestInput struct {
	RequestDate string `json:"requestDate"`
	RequestTime string `json:"requestTime"`
	MachineName string `json:"machineName"`
	Location    string `json:"location"`
	MachineNo   string `json:"machineNo"`
	Department  string `json:"department"`
	RepairType  string `json:"repairType"`
	Problem     string `json:"problem"`
	Requester   string `json:"requester"`
}

type AcceptInput struct {
	ServiceType  string `json:"serviceType"`
	Target       string `json:"target"`
	Receiver     string `json:"receiver"`
	ReceivedDate string `json:"receivedDate"`
	ReceivedTime string `json:"receivedTime"`
}

type CompleteInput struct {
	RepairDetail string `json:"repairDetail"`
	RepairDate   string `json:"repairDate"`
	RepairTime   string `json:"repairTime"`
	RepairPlace  string `json:"repairPlace"`
	Engineer     string `json:"engineer"`
}

type VerifyInput struct {
	Verification     domain.Verification `json:"verification"`
	VerificationNote string              `json:"verificationNote"`
	VerifiedDate     string              `json:"verifiedDate"`
}

type ChecklistInput struct {
	TemplateCode string        `json:"templateCode"`
	Period       string        `json:"period"`
	PIC          string        `json:"pic"`
	Weeks        []domain.Week `json:"weeks"`
	Notes        string        `json:"notes"`
}

var (
	datePattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	periodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
)

func (in *RequestInput) apply(r *domain.Request) error {
	for label, value := range map[string]string{
		"Nama mesin": in.MachineName, "Lokasi": in.Location, "Bagian pemohon": in.Department,
		"Deskripsi masalah": in.Problem, "Nama pengaju": in.Requester,
	} {
		if strings.TrimSpace(value) == "" {
			return apperrors.NewBadRequest(label + " wajib diisi")
		}
	}
	if !datePattern.MatchString(in.RequestDate) {
		return apperrors.NewBadRequest("Tanggal pengajuan wajib diisi")
	}
	if in.RepairType != domain.RepairPreventive && in.RepairType != domain.RepairBreakdown {
		return apperrors.NewBadRequest("Jenis perbaikan harus preventive atau breakdown")
	}
	r.RequestDate, r.RequestTime = in.RequestDate, in.RequestTime
	r.MachineName, r.Location = strings.TrimSpace(in.MachineName), strings.TrimSpace(in.Location)
	r.MachineNo, r.Department = strings.TrimSpace(in.MachineNo), strings.TrimSpace(in.Department)
	r.RepairType, r.Problem = in.RepairType, strings.TrimSpace(in.Problem)
	r.Requester = strings.TrimSpace(in.Requester)
	return nil
}

func find[T any](ctx context.Context, db *gorm.DB, id uuid.UUID) (*T, error) {
	var out T
	if err := db.WithContext(ctx).First(&out, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFound("Dokumen maintenance tidak ditemukan")
		}
		return nil, apperrors.NewInternal(err, "Gagal membaca dokumen maintenance")
	}
	return &out, nil
}

func (uc *UseCase) save(ctx context.Context, value any) error {
	if err := uc.db.WithContext(ctx).Save(value).Error; err != nil {
		return apperrors.NewInternal(err, "Gagal menyimpan dokumen maintenance")
	}
	return nil
}

func (uc *UseCase) ListRequests(ctx context.Context, month, status string) ([]domain.Request, error) {
	q := uc.db.WithContext(ctx)
	if periodPattern.MatchString(month) {
		q = q.Where("request_date LIKE ?", month+"-%")
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	out := []domain.Request{}
	if err := q.Order("request_date DESC, created_at DESC").Find(&out).Error; err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar permintaan perbaikan")
	}
	return out, nil
}

func (uc *UseCase) CreateRequest(ctx context.Context, in RequestInput) (*domain.Request, error) {
	r := &domain.Request{Status: domain.RequestSubmitted}
	if err := in.apply(r); err != nil {
		return nil, err
	}
	no, err := docseq.Next(ctx, uc, "PMP", r.RequestDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen PMP")
	}
	r.DocumentNo = no
	return r, uc.save(ctx, r)
}

// UpdateRequest changes the request part, only until maintenance accepts it.
func (uc *UseCase) UpdateRequest(ctx context.Context, id uuid.UUID, in RequestInput) (*domain.Request, error) {
	r, err := find[domain.Request](ctx, uc.db, id)
	if err != nil {
		return nil, err
	}
	if r.Status != domain.RequestSubmitted {
		return nil, apperrors.NewConflict("Permintaan sudah diterima maintenance dan tidak bisa diubah")
	}
	if err := in.apply(r); err != nil {
		return nil, err
	}
	return r, uc.save(ctx, r)
}

func (uc *UseCase) DeleteRequest(ctx context.Context, id uuid.UUID) error {
	r, err := find[domain.Request](ctx, uc.db, id)
	if err != nil {
		return err
	}
	if r.Status != domain.RequestSubmitted {
		return apperrors.NewConflict("Permintaan sudah diproses dan tidak bisa dihapus")
	}
	return uc.db.WithContext(ctx).Delete(r).Error
}

// transition loads a request, applies one workflow step and saves it.
func (uc *UseCase) transition(ctx context.Context, id uuid.UUID, step func(*domain.Request) error) (*domain.Request, error) {
	r, err := find[domain.Request](ctx, uc.db, id)
	if err != nil {
		return nil, err
	}
	if err := step(r); err != nil {
		return nil, apperrors.NewBadRequest(err.Error())
	}
	return r, uc.save(ctx, r)
}

func (uc *UseCase) AcceptRequest(ctx context.Context, id uuid.UUID, in AcceptInput) (*domain.Request, error) {
	return uc.transition(ctx, id, func(r *domain.Request) error {
		return r.Accept(in.ServiceType, in.Target, in.Receiver, in.ReceivedDate, in.ReceivedTime)
	})
}

func (uc *UseCase) CompleteRequest(ctx context.Context, id uuid.UUID, in CompleteInput) (*domain.Request, error) {
	return uc.transition(ctx, id, func(r *domain.Request) error {
		return r.Complete(in.RepairDetail, in.RepairDate, in.RepairTime, in.RepairPlace, in.Engineer)
	})
}

// VerifyRequest signs with the logged-in user's name, not a typed one.
func (uc *UseCase) VerifyRequest(ctx context.Context, id uuid.UUID, in VerifyInput) (*domain.Request, error) {
	if !datePattern.MatchString(in.VerifiedDate) {
		return nil, apperrors.NewBadRequest("Tanggal verifikasi wajib diisi")
	}
	return uc.transition(ctx, id, func(r *domain.Request) error {
		return r.Verify(in.Verification, in.VerificationNote, actor.DisplayNameFrom(ctx), in.VerifiedDate)
	})
}

func (uc *UseCase) ListChecklists(ctx context.Context, period, templateCode string) ([]domain.Checklist, error) {
	q := uc.db.WithContext(ctx)
	if period != "" {
		q = q.Where("period = ?", period)
	}
	if templateCode != "" {
		q = q.Where("template_code = ?", templateCode)
	}
	out := []domain.Checklist{}
	if err := q.Order("period DESC, template_code").Find(&out).Error; err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil daftar ceklis perawatan")
	}
	return out, nil
}

// cleanWeeks pads to four columns and drops answers for unknown points.
func cleanWeeks(weeks []domain.Week, points []domain.Point) ([]domain.Week, error) {
	if len(weeks) > domain.WeeksPerSheet {
		return nil, apperrors.NewBadRequest("Ceklis hanya memiliki 4 minggu")
	}
	out := make([]domain.Week, domain.WeeksPerSheet)
	for i := range out {
		out[i].Cells = map[string]domain.Cell{}
		if i >= len(weeks) {
			continue
		}
		w := weeks[i]
		if w.Date != "" && !datePattern.MatchString(w.Date) {
			return nil, apperrors.NewBadRequest("Tanggal pelaksanaan tidak valid")
		}
		out[i].Date, out[i].Performer = w.Date, strings.TrimSpace(w.Performer)
		for _, p := range points {
			cell := w.Cells[p.Key]
			cell.Note = strings.TrimSpace(cell.Note)
			if cell.OK {
				cell.Note = ""
			}
			if cell.OK || cell.Note != "" {
				out[i].Cells[p.Key] = cell
			}
		}
		if len(out[i].Cells) > 0 && (out[i].Date == "" || out[i].Performer == "") {
			return nil, apperrors.NewBadRequest("Tanggal dan paraf pelaksana wajib diisi untuk minggu yang dicek")
		}
	}
	return out, nil
}

// CreateChecklist opens the sheet for one room and month; there is only one.
func (uc *UseCase) CreateChecklist(ctx context.Context, in ChecklistInput) (*domain.Checklist, error) {
	tpl, ok := domain.TemplateByCode(in.TemplateCode)
	if !ok {
		return nil, apperrors.NewBadRequest("Jenis form PAM tidak dikenal")
	}
	if !periodPattern.MatchString(in.Period) {
		return nil, apperrors.NewBadRequest("Bulan/tahun wajib diisi")
	}
	weeks, err := cleanWeeks(in.Weeks, tpl.Points)
	if err != nil {
		return nil, err
	}
	var count int64
	if err := uc.db.WithContext(ctx).Model(&domain.Checklist{}).
		Where("template_code = ? AND period = ?", tpl.Code, in.Period).Count(&count).Error; err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa ceklis perawatan")
	}
	if count > 0 {
		return nil, apperrors.NewConflict("Ceklis " + tpl.Room + " untuk bulan ini sudah ada")
	}
	no, err := docseq.Next(ctx, uc, "PAM", in.Period+"-01")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor dokumen PAM")
	}
	c := &domain.Checklist{
		DocumentNo: no, TemplateCode: tpl.Code, Period: in.Period, Room: tpl.Room, Revision: tpl.Revision,
		PIC: strings.TrimSpace(in.PIC), Points: tpl.Points, Weeks: weeks,
		Notes: strings.TrimSpace(in.Notes), Status: domain.ChecklistOpen,
	}
	return c, uc.save(ctx, c)
}

func (uc *UseCase) openChecklist(ctx context.Context, id uuid.UUID) (*domain.Checklist, error) {
	c, err := find[domain.Checklist](ctx, uc.db, id)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.ChecklistOpen {
		return nil, apperrors.NewConflict("Ceklis sudah diperiksa Supervisor dan terkunci")
	}
	return c, nil
}

func (uc *UseCase) UpdateChecklist(ctx context.Context, id uuid.UUID, in ChecklistInput) (*domain.Checklist, error) {
	c, err := uc.openChecklist(ctx, id)
	if err != nil {
		return nil, err
	}
	weeks, err := cleanWeeks(in.Weeks, c.Points)
	if err != nil {
		return nil, err
	}
	c.PIC, c.Weeks, c.Notes = strings.TrimSpace(in.PIC), weeks, strings.TrimSpace(in.Notes)
	return c, uc.save(ctx, c)
}

func (uc *UseCase) DeleteChecklist(ctx context.Context, id uuid.UUID) error {
	c, err := uc.openChecklist(ctx, id)
	if err != nil {
		return err
	}
	return uc.db.WithContext(ctx).Delete(c).Error
}

// CheckChecklist is the Supervisor Produksi signature; it locks the sheet.
func (uc *UseCase) CheckChecklist(ctx context.Context, id uuid.UUID, date string) (*domain.Checklist, error) {
	if !datePattern.MatchString(date) {
		return nil, apperrors.NewBadRequest("Tanggal pemeriksaan wajib diisi")
	}
	c, err := uc.openChecklist(ctx, id)
	if err != nil {
		return nil, err
	}
	filled := false
	for _, w := range c.Weeks {
		filled = filled || len(w.Cells) > 0
	}
	if !filled {
		return nil, apperrors.NewBadRequest("Ceklis belum diisi")
	}
	c.Status, c.Supervisor, c.CheckedDate = domain.ChecklistChecked, actor.DisplayNameFrom(ctx), date
	return c, uc.save(ctx, c)
}
