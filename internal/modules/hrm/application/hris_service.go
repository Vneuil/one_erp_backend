package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// ── DTOs ─────────────────────────────────────────────────────────────────────

type OnboardingStatusDTO struct {
	HasEmployeeProfile    bool       `json:"hasEmployeeProfile"`
	EmployeeID            *uuid.UUID `json:"employeeId,omitempty"`
	EmployeeName          string     `json:"employeeName"`
	NIP                   string     `json:"nip,omitempty"`
	Department            string     `json:"department,omitempty"`
	Position              string     `json:"position,omitempty"`
	JobDescription        string     `json:"jobDescription"`
	JobdescVersion        int        `json:"jobdescVersion"`
	IsJobdescAcknowledged bool       `json:"isJobdescAcknowledged"`
	JobdescAcknowledgedAt *time.Time `json:"jobdescAcknowledgedAt,omitempty"`
	RequiresJobdescAck    bool       `json:"requiresJobdescAck"`
}

type CertificateDTO struct {
	CompetencyName   string `json:"competencyName"`
	CertificateTitle string `json:"certificateTitle"`
	Issuer           string `json:"issuer"`
	IssueDate        string `json:"issueDate"`
	ExpiryDate       string `json:"expiryDate"`
	Notes            string `json:"notes"`
}

type SaveKPIParameterDTO struct {
	ID          *uuid.UUID `json:"id,omitempty"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Weight      float64    `json:"weight"`
	MinScore    float64    `json:"minScore"`
	MaxScore    float64    `json:"maxScore"`
	RubricJSON  string     `json:"rubricJson"`
	SortOrder   int        `json:"sortOrder"`
	IsActive    *bool      `json:"isActive"`
}

type KPIEvaluationItemInput struct {
	ParameterID uuid.UUID `json:"parameterId"`
	Score       float64   `json:"score"`
	Notes       string    `json:"notes"`
}

type SaveKPIEvaluationDTO struct {
	EmployeeID      uuid.UUID                `json:"employeeId"`
	EvaluationYear  int                      `json:"evaluationYear"`
	EvaluationDate  string                   `json:"evaluationDate"`
	StrengthsNote   string                   `json:"strengthsNote"`
	ImprovementNote string                   `json:"improvementNote"`
	Recommendation  string                   `json:"recommendation"`
	Items           []KPIEvaluationItemInput `json:"items"`
}

type SaveTrainingScheduleDTO struct {
	Year                      int    `json:"year"`
	Title                     string `json:"title"`
	Category                  string `json:"category"`
	TrainerName               string `json:"trainerName"`
	Organizer                 string `json:"organizer"`
	StartDate                 string `json:"startDate"`
	EndDate                   string `json:"endDate"`
	Location                  string `json:"location"`
	TargetDepartment          string `json:"targetDepartment"`
	Description               string `json:"description"`
	QuestionnaireTemplateJSON string `json:"questionnaireTemplateJson"`
	Status                    string `json:"status"`
}

type AssignParticipantsDTO struct {
	EmployeeIDs []uuid.UUID `json:"employeeIds"`
}

type SubmitTrainingEvaluationDTO struct {
	TrainingScheduleID uuid.UUID      `json:"trainingScheduleId"`
	EmployeeID         *uuid.UUID     `json:"employeeId,omitempty"`
	ContentScore       float64        `json:"contentScore"`
	TrainerScore       float64        `json:"trainerScore"`
	FacilityScore      float64        `json:"facilityScore"`
	ApplicabilityScore float64        `json:"applicabilityScore"`
	Answers            map[string]any `json:"answers"`
	KeyTakeaways       string         `json:"keyTakeaways"`
	Suggestions        string         `json:"suggestions"`
}

type TrainingScheduleReportDTO struct {
	ScheduleID         uuid.UUID                   `json:"scheduleId"`
	Year               int                         `json:"year"`
	Title              string                      `json:"title"`
	Category           string                      `json:"category"`
	TrainerName        string                      `json:"trainerName"`
	StartDate          string                      `json:"startDate"`
	EndDate            string                      `json:"endDate"`
	Status             string                      `json:"status"`
	ParticipantCount   int                         `json:"participantCount"`
	SubmittedCount     int                         `json:"submittedCount"`
	CompletionRatePct  float64                     `json:"completionRatePct"`
	AvgContentScore    float64                     `json:"avgContentScore"`
	AvgTrainerScore    float64                     `json:"avgTrainerScore"`
	AvgFacilityScore   float64                     `json:"avgFacilityScore"`
	AvgApplicability   float64                     `json:"avgApplicabilityScore"`
	AvgOverallScore    float64                     `json:"avgOverallScore"`
	Evaluations        []domain.TrainingEvaluation `json:"evaluations,omitempty"`
}

type TrainingReportSummaryDTO struct {
	TotalSchedules     int                         `json:"totalSchedules"`
	TotalParticipants  int                         `json:"totalParticipants"`
	TotalSubmitted     int                         `json:"totalSubmitted"`
	OverallCompletion  float64                     `json:"overallCompletionPct"`
	OverallAvgScore    float64                     `json:"overallAvgScore"`
	Schedules          []TrainingScheduleReportDTO `json:"schedules"`
}

type SaveRequisitionDTO struct {
	Department              string `json:"department"`
	PositionTitle           string `json:"positionTitle"`
	HeadcountNeeded         int    `json:"headcountNeeded"`
	ContractStatusRequested string `json:"contractStatusRequested"`
	ReasonType              string `json:"reasonType"`
	ReasonDetail            string `json:"reasonDetail"`
	MinEducation            string `json:"minEducation"`
	RequiredSkills          string `json:"requiredSkills"`
	ProposedJobdesc         string `json:"proposedJobdesc"`
	TargetJoinDate          string `json:"targetJoinDate"`
	Priority                string `json:"priority"`
	Status                  string `json:"status"`
}

type ReviewRequisitionDTO struct {
	Decision    string `json:"decision"` // APPROVED | REJECTED | FULFILLED
	ReviewNotes string `json:"reviewNotes"`
}

// ── Service ──────────────────────────────────────────────────────────────────

type HRISService struct {
	hrmRepo     domain.HRMRepository
	hrisRepo    domain.HRISRepository
	store       storage.Storage
	provisioner AccountProvisioner
}

func NewHRISService(hrmRepo domain.HRMRepository, hrisRepo domain.HRISRepository, store storage.Storage, provisioner AccountProvisioner) *HRISService {
	return &HRISService{
		hrmRepo:     hrmRepo,
		hrisRepo:    hrisRepo,
		store:       store,
		provisioner: provisioner,
	}
}

func (s *HRISService) SeedKPIParameters(ctx context.Context) error {
	count, err := s.hrisRepo.CountKPIParameters(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	defaults := []domain.KPIParameter{
		{Code: "ATTITUDE", Name: "Attitude", Description: "Sikap kerja, kedisiplinan, etika komunikasi, dan kepatuhan terhadap peraturan perusahaan.", Weight: 20, MinScore: 1, MaxScore: 100, SortOrder: 1, IsActive: true},
		{Code: "WAWASAN", Name: "Wawasan", Description: "Pemahaman bisnis, proses kerja divisi, serta pengetahuan teknis terkait bidang tugas.", Weight: 20, MinScore: 1, MaxScore: 100, SortOrder: 2, IsActive: true},
		{Code: "PENDIDIKAN", Name: "Pendidikan", Description: "Kesesuaian latar belakang pendidikan formal dan peningkatan kapasitas akademik/profesional.", Weight: 20, MinScore: 1, MaxScore: 100, SortOrder: 3, IsActive: true},
		{Code: "PELATIHAN", Name: "Pelatihan", Description: "Partisipasi aktif dalam training, sertifikasi kompetensi, dan penerapan materi pelatihan.", Weight: 20, MinScore: 1, MaxScore: 100, SortOrder: 4, IsActive: true},
		{Code: "PELAKSANAAN_KERJA", Name: "Pelaksanaan Kerja", Description: "Ketepatan waktu, kualitas output, pencapaian target, dan tanggung jawab pekerjaan harian.", Weight: 20, MinScore: 1, MaxScore: 100, SortOrder: 5, IsActive: true},
	}
	for i := range defaults {
		if err := s.hrisRepo.CreateKPIParameter(ctx, &defaults[i]); err != nil {
			return err
		}
	}
	return nil
}

// ── Self-Service & First-Login Jobdesc Gate ──────────────────────────────────

func (s *HRISService) GetOnboardingStatus(ctx context.Context, userID uuid.UUID, email, fallbackRoleJobdesc string) (*OnboardingStatusDTO, error) {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa status onboarding karyawan")
	}
	if emp == nil {
		return &OnboardingStatusDTO{
			HasEmployeeProfile:    false,
			EmployeeName:          actor.DisplayNameFrom(ctx),
			JobDescription:        fallbackRoleJobdesc,
			JobdescVersion:        1,
			IsJobdescAcknowledged: true,
			RequiresJobdescAck:    false,
		}, nil
	}
	jd := strings.TrimSpace(emp.JobDescription)
	if jd == "" {
		jd = strings.TrimSpace(fallbackRoleJobdesc)
	}
	if jd == "" {
		jd = fmt.Sprintf("Menjalankan tugas dan tanggung jawab sebagai %s pada divisi %s sesuai standar operasional perusahaan.", emp.Role, emp.Department)
	}
	requiresAck := !emp.IsJobdescAcknowledged && isEmployeeOnlyCtx(ctx)
	return &OnboardingStatusDTO{
		HasEmployeeProfile:    true,
		EmployeeID:            &emp.ID,
		EmployeeName:          emp.Name,
		NIP:                   emp.NIP,
		Department:            emp.Department,
		Position:              emp.Role,
		JobDescription:        jd,
		JobdescVersion:        maxInt(1, emp.JobdescVersion),
		IsJobdescAcknowledged: emp.IsJobdescAcknowledged,
		JobdescAcknowledgedAt: emp.JobdescAcknowledgedAt,
		RequiresJobdescAck:    requiresAck,
	}, nil
}

func isEmployeeOnlyCtx(ctx context.Context) bool {
	if actor.IsRBACActive(ctx) {
		perms, ok := actor.PermissionsFrom(ctx)
		if !ok {
			return false
		}
		for _, p := range perms {
			if p.CanView || p.CanCreate || p.CanEdit || p.CanManage || p.CanApprove {
				return false
			}
		}
		return true
	}
	return isEmployeeOnlyRoles(actor.RolesFrom(ctx))
}

func isEmployeeOnlyRoles(roles []string) bool {
	hasEmployee := false
	for _, r := range roles {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "admin", "superadmin", "super_admin", "owner", "manager":
			return false
		case "employee":
			hasEmployee = true
		}
	}
	return hasEmployee
}

func (s *HRISService) AcknowledgeJobdesc(ctx context.Context, userID uuid.UUID, email, fallbackRoleJobdesc, ip, userAgent string) (*OnboardingStatusDTO, error) {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat profil karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Profil karyawan belum terdaftar untuk akun ini")
	}
	jd := strings.TrimSpace(emp.JobDescription)
	if jd == "" {
		jd = strings.TrimSpace(fallbackRoleJobdesc)
	}
	if jd == "" {
		jd = fmt.Sprintf("Menjalankan tugas dan tanggung jawab sebagai %s pada divisi %s.", emp.Role, emp.Department)
	}
	now := time.Now().UTC()
	ver := maxInt(1, emp.JobdescVersion)

	ack := &domain.JobdescAcknowledgment{
		EmployeeID:      emp.ID,
		UserID:          &userID,
		JobdescSnapshot: jd,
		JobdescVersion:  ver,
		AcknowledgedAt:  now,
		IPAddress:       ip,
		UserAgent:       truncateStr(userAgent, 490),
	}
	if err := s.hrisRepo.CreateJobdescAck(ctx, ack); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan bukti persetujuan Job Description")
	}
	emp.IsJobdescAcknowledged = true
	emp.JobdescAcknowledgedAt = &now
	if emp.UserID == nil && userID != uuid.Nil {
		uid := userID
		emp.UserID = &uid
	}
	if err := s.hrmRepo.UpdateEmployee(ctx, emp); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui status onboarding karyawan")
	}
	return &OnboardingStatusDTO{
		HasEmployeeProfile:    true,
		EmployeeID:            &emp.ID,
		EmployeeName:          emp.Name,
		NIP:                   emp.NIP,
		Department:            emp.Department,
		Position:              emp.Role,
		JobDescription:        jd,
		JobdescVersion:        ver,
		IsJobdescAcknowledged: true,
		JobdescAcknowledgedAt: &now,
		RequiresJobdescAck:    false,
	}, nil
}

func (s *HRISService) ListJobdescAudit(ctx context.Context, employeeID uuid.UUID) ([]domain.JobdescAcknowledgment, error) {
	items, err := s.hrisRepo.ListJobdescAcksByEmployee(ctx, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat persetujuan Jobdesc")
	}
	return items, nil
}

func (s *HRISService) GetMyEmployeeProfile(ctx context.Context, userID uuid.UUID, email string) (*EmployeeResponseDTO, error) {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat profil karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Profil karyawan tidak ditemukan")
	}
	return MaskEmployeeSalary(ctx, ToEmployeeResponse(emp)), nil
}

func (s *HRISService) ResetEmployeeAccount(ctx context.Context, employeeID uuid.UUID, companyID uuid.UUID) (*ProvisionedAccountDTO, error) {
	if s.provisioner == nil {
		return nil, apperrors.NewServiceUnavailable("Layanan auto-provisioning akun belum aktif")
	}
	emp, err := s.hrmRepo.GetEmployeeByID(ctx, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Karyawan tidak ditemukan")
	}
	if strings.TrimSpace(emp.Email) == "" {
		return nil, apperrors.NewBadRequest("Karyawan belum memiliki email untuk akun login")
	}
	if emp.UserID == nil {
		if err := ensureAccountUnclaimed(ctx, s.provisioner, s.hrmRepo, emp.Email); err != nil {
			return nil, err
		}
		acc, err := s.provisioner.ProvisionEmployeeAccount(ctx, companyID, emp.Name, emp.Email, nil)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal membuat akun login karyawan")
		}
		if acc != nil {
			uid := acc.UserID
			emp.UserID = &uid
			_ = s.hrmRepo.UpdateEmployee(ctx, emp)
		}
		return acc, nil
	}
	tempPass, err := s.provisioner.ResetEmployeePassword(ctx, *emp.UserID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mereset kata sandi akun karyawan")
	}
	return &ProvisionedAccountDTO{
		UserID:            *emp.UserID,
		Email:             emp.Email,
		TemporaryPassword: tempPass,
		IsNewAccount:      false,
	}, nil
}

// ── Certificates ─────────────────────────────────────────────────────────────

func (s *HRISService) UploadCertificate(ctx context.Context, employeeID uuid.UUID, dto CertificateDTO, filename string, data []byte) (*domain.EmployeeCertificate, error) {
	emp, err := s.hrmRepo.GetEmployeeByID(ctx, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Karyawan tidak ditemukan")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pdf", ".jpg", ".jpeg", ".png":
	default:
		return nil, apperrors.NewBadRequest("Format sertifikat hanya mendukung PDF, JPG, atau PNG")
	}
	title := strings.TrimSpace(dto.CertificateTitle)
	if title == "" {
		title = strings.TrimSpace(dto.CompetencyName)
	}
	if title == "" {
		return nil, apperrors.NewBadRequest("Judul sertifikat atau nama kompetensi wajib diisi")
	}
	comp := strings.TrimSpace(dto.CompetencyName)
	if comp == "" {
		comp = title
	}

	stored, err := attachment.Save(ctx, s.store, "hris/certificates/"+employeeID.String(), filename, data)
	if err != nil {
		return nil, err
	}

	cert := &domain.EmployeeCertificate{
		EmployeeID:       employeeID,
		CompetencyName:   comp,
		CertificateTitle: title,
		Issuer:           strings.TrimSpace(dto.Issuer),
		IssueDate:        strings.TrimSpace(dto.IssueDate),
		ExpiryDate:       strings.TrimSpace(dto.ExpiryDate),
		Notes:            strings.TrimSpace(dto.Notes),
		FileName:         stored.Name,
		ContentType:      stored.ContentType,
		FileSize:         stored.Size,
		StorageKey:       stored.Key,
		UploadedBy:       actor.DisplayNameFrom(ctx),
	}
	if err := s.hrisRepo.CreateCertificate(ctx, cert); err != nil {
		attachment.Discard(ctx, s.store, stored.Key)
		return nil, apperrors.NewInternal(err, "Gagal menyimpan metadata sertifikat")
	}
	return cert, nil
}

func (s *HRISService) ListCertificates(ctx context.Context, employeeID uuid.UUID) ([]domain.EmployeeCertificate, error) {
	items, err := s.hrisRepo.ListCertificatesByEmployee(ctx, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar sertifikat")
	}
	return items, nil
}

func (s *HRISService) GetCertificateFile(ctx context.Context, certID uuid.UUID) (*domain.EmployeeCertificate, []byte, error) {
	cert, err := s.hrisRepo.GetCertificateByID(ctx, certID)
	if err != nil {
		return nil, nil, apperrors.NewInternal(err, "Gagal memuat sertifikat")
	}
	if cert == nil {
		return nil, nil, apperrors.NewNotFound("Sertifikat tidak ditemukan")
	}
	data, err := attachment.Load(ctx, s.store, cert.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return cert, data, nil
}

func (s *HRISService) DeleteCertificate(ctx context.Context, certID uuid.UUID) error {
	cert, err := s.hrisRepo.GetCertificateByID(ctx, certID)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memuat sertifikat")
	}
	if cert == nil {
		return apperrors.NewNotFound("Sertifikat tidak ditemukan")
	}
	if err := s.hrisRepo.DeleteCertificate(ctx, certID); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus sertifikat")
	}
	attachment.Discard(ctx, s.store, cert.StorageKey)
	return nil
}

// ── KPI Parameters & Annual Evaluations ──────────────────────────────────────

func (s *HRISService) ListKPIParameters(ctx context.Context, activeOnly bool) ([]domain.KPIParameter, error) {
	_ = s.SeedKPIParameters(ctx)
	items, err := s.hrisRepo.ListKPIParameters(ctx, activeOnly)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat parameter KPI")
	}
	return items, nil
}

func (s *HRISService) SaveKPIParameter(ctx context.Context, dto SaveKPIParameterDTO) (*domain.KPIParameter, error) {
	name := strings.TrimSpace(dto.Name)
	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	if name == "" {
		return nil, apperrors.NewBadRequest("Nama parameter KPI wajib diisi")
	}
	if code == "" {
		code = strings.ReplaceAll(strings.ToUpper(name), " ", "_")
	}
	if dto.Weight < 0 || dto.MaxScore <= 0 || dto.MinScore < 0 || dto.MinScore >= dto.MaxScore {
		return nil, apperrors.NewBadRequest("Bobot dan skala nilai parameter KPI tidak valid")
	}
	rubric := strings.TrimSpace(dto.RubricJSON)
	if rubric == "" {
		rubric = "{}"
	}
	active := true
	if dto.IsActive != nil {
		active = *dto.IsActive
	}

	if dto.ID != nil && *dto.ID != uuid.Nil {
		existing, err := s.hrisRepo.GetKPIParameterByID(ctx, *dto.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat parameter KPI")
		}
		if existing == nil {
			return nil, apperrors.NewNotFound("Parameter KPI tidak ditemukan")
		}
		existing.Code = code
		existing.Name = name
		existing.Description = strings.TrimSpace(dto.Description)
		existing.Weight = dto.Weight
		existing.MinScore = dto.MinScore
		existing.MaxScore = dto.MaxScore
		existing.RubricJSON = rubric
		existing.SortOrder = dto.SortOrder
		existing.IsActive = active
		if err := s.hrisRepo.UpdateKPIParameter(ctx, existing); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memperbarui parameter KPI")
		}
		return existing, nil
	}

	param := &domain.KPIParameter{
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(dto.Description),
		Weight:      dto.Weight,
		MinScore:    dto.MinScore,
		MaxScore:    dto.MaxScore,
		RubricJSON:  rubric,
		SortOrder:   dto.SortOrder,
		IsActive:    active,
	}
	if err := s.hrisRepo.CreateKPIParameter(ctx, param); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menambahkan parameter KPI")
	}
	return param, nil
}

func (s *HRISService) DeleteKPIParameter(ctx context.Context, id uuid.UUID) error {
	if err := s.hrisRepo.DeleteKPIParameter(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus parameter KPI")
	}
	return nil
}

func gradeFromScore(score float64) string {
	switch {
	case score >= 85:
		return "A"
	case score >= 70:
		return "B"
	case score >= 55:
		return "C"
	default:
		return "D"
	}
}

func (s *HRISService) buildEvaluationItems(ctx context.Context, inputs []KPIEvaluationItemInput) ([]domain.KPIEvaluationItem, float64, error) {
	params, err := s.ListKPIParameters(ctx, true)
	if err != nil {
		return nil, 0, err
	}
	byID := make(map[uuid.UUID]domain.KPIParameter, len(params))
	var totalWeight float64
	for _, p := range params {
		byID[p.ID] = p
		totalWeight += p.Weight
	}
	if len(inputs) == 0 {
		return nil, 0, apperrors.NewBadRequest("Minimal satu item penilaian KPI wajib diisi")
	}

	items := make([]domain.KPIEvaluationItem, 0, len(inputs))
	var totalWeighted float64
	for _, in := range inputs {
		p, ok := byID[in.ParameterID]
		if !ok {
			return nil, 0, apperrors.NewBadRequest("Parameter KPI tidak ditemukan atau tidak aktif")
		}
		if in.Score < p.MinScore || in.Score > p.MaxScore {
			return nil, 0, apperrors.NewBadRequest(fmt.Sprintf("Nilai %s harus antara %.0f dan %.0f", p.Name, p.MinScore, p.MaxScore))
		}
		norm := 0.0
		if p.MaxScore > 0 {
			norm = in.Score / p.MaxScore
		}
		w := p.Weight
		if totalWeight > 0 && math.Abs(totalWeight-100) > 0.01 {
			w = (p.Weight / totalWeight) * 100
		}
		ws := math.Round(norm*w*100) / 100
		totalWeighted += ws
		items = append(items, domain.KPIEvaluationItem{
			ParameterID:      p.ID,
			ParameterName:    p.Name,
			WeightSnapshot:   p.Weight,
			MaxScoreSnapshot: p.MaxScore,
			Score:            in.Score,
			WeightedScore:    ws,
			Notes:            strings.TrimSpace(in.Notes),
		})
	}
	return items, math.Round(totalWeighted*100) / 100, nil
}

func (s *HRISService) CreateKPIEvaluation(ctx context.Context, dto SaveKPIEvaluationDTO) (*domain.KPIEvaluation, error) {
	emp, err := s.hrmRepo.GetEmployeeByID(ctx, dto.EmployeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Karyawan tidak ditemukan")
	}
	year := dto.EvaluationYear
	if year <= 2000 {
		year = time.Now().Year()
	}
	existing, err := s.hrisRepo.FindKPIEvaluationByEmpYear(ctx, dto.EmployeeID, year)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa evaluasi KPI tahunan")
	}
	if existing != nil {
		return nil, apperrors.NewConflict(fmt.Sprintf("Evaluasi kompetensi untuk %s tahun %d sudah ada", emp.Name, year))
	}

	items, total, err := s.buildEvaluationItems(ctx, dto.Items)
	if err != nil {
		return nil, err
	}
	evalDate := strings.TrimSpace(dto.EvaluationDate)
	if evalDate == "" {
		evalDate = time.Now().Format("2006-01-02")
	}
	uid := actor.UserIDFrom(ctx)
	var evalUID *uuid.UUID
	if uid != uuid.Nil {
		evalUID = &uid
	}

	ev := &domain.KPIEvaluation{
		EmployeeID:         emp.ID,
		EmployeeName:       emp.Name,
		Department:         emp.Department,
		EvaluationYear:     year,
		EvaluationDate:     evalDate,
		EvaluatorUserID:    evalUID,
		EvaluatorName:      actor.DisplayNameFrom(ctx),
		TotalWeightedScore: total,
		FinalGrade:         gradeFromScore(total),
		StrengthsNote:      strings.TrimSpace(dto.StrengthsNote),
		ImprovementNote:    strings.TrimSpace(dto.ImprovementNote),
		Recommendation:     strings.TrimSpace(dto.Recommendation),
		Status:             "DRAFT",
		Items:              items,
	}
	if err := s.hrisRepo.CreateKPIEvaluation(ctx, ev); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan evaluasi kompetensi")
	}
	return ev, nil
}

func (s *HRISService) UpdateKPIEvaluation(ctx context.Context, id uuid.UUID, dto SaveKPIEvaluationDTO) (*domain.KPIEvaluation, error) {
	ev, err := s.hrisRepo.GetKPIEvaluationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi kompetensi")
	}
	if ev == nil {
		return nil, apperrors.NewNotFound("Evaluasi kompetensi tidak ditemukan")
	}
	if ev.Status == "FINALIZED" {
		return nil, apperrors.NewBadRequest("Evaluasi kompetensi yang sudah difinalisasi tidak dapat diubah")
	}
	items, total, err := s.buildEvaluationItems(ctx, dto.Items)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(dto.EvaluationDate) != "" {
		ev.EvaluationDate = strings.TrimSpace(dto.EvaluationDate)
	}
	ev.StrengthsNote = strings.TrimSpace(dto.StrengthsNote)
	ev.ImprovementNote = strings.TrimSpace(dto.ImprovementNote)
	ev.Recommendation = strings.TrimSpace(dto.Recommendation)
	ev.TotalWeightedScore = total
	ev.FinalGrade = gradeFromScore(total)
	ev.Items = items
	if err := s.hrisRepo.UpdateKPIEvaluation(ctx, ev); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui evaluasi kompetensi")
	}
	return ev, nil
}

func (s *HRISService) FinalizeKPIEvaluation(ctx context.Context, id uuid.UUID) (*domain.KPIEvaluation, error) {
	ev, err := s.hrisRepo.GetKPIEvaluationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi kompetensi")
	}
	if ev == nil {
		return nil, apperrors.NewNotFound("Evaluasi kompetensi tidak ditemukan")
	}
	now := time.Now().UTC()
	ev.Status = "FINALIZED"
	ev.FinalizedAt = &now
	if err := s.hrisRepo.UpdateKPIEvaluation(ctx, ev); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memfinalisasi evaluasi kompetensi")
	}
	return ev, nil
}

func (s *HRISService) ListKPIEvaluations(ctx context.Context, year int, employeeID *uuid.UUID) ([]domain.KPIEvaluation, error) {
	items, err := s.hrisRepo.ListKPIEvaluations(ctx, year, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar evaluasi kompetensi")
	}
	return items, nil
}

func (s *HRISService) GetKPIEvaluation(ctx context.Context, id uuid.UUID) (*domain.KPIEvaluation, error) {
	ev, err := s.hrisRepo.GetKPIEvaluationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi kompetensi")
	}
	if ev == nil {
		return nil, apperrors.NewNotFound("Evaluasi kompetensi tidak ditemukan")
	}
	return ev, nil
}

// ── Training Schedules, Evaluations & Reports ────────────────────────────────

func (s *HRISService) CreateTrainingSchedule(ctx context.Context, dto SaveTrainingScheduleDTO) (*domain.TrainingSchedule, error) {
	title := strings.TrimSpace(dto.Title)
	if title == "" || strings.TrimSpace(dto.StartDate) == "" || strings.TrimSpace(dto.EndDate) == "" {
		return nil, apperrors.NewBadRequest("Judul, tanggal mulai, dan tanggal selesai training wajib diisi")
	}
	year := dto.Year
	if year <= 2000 {
		year = time.Now().Year()
	}
	status := strings.ToUpper(strings.TrimSpace(dto.Status))
	if status == "" {
		status = "PLANNED"
	}
	tmpl := strings.TrimSpace(dto.QuestionnaireTemplateJSON)
	if tmpl == "" {
		tmpl = `["Relevansi & kualitas materi","Kompetensi & penyampaian pemateri","Kenyamanan fasilitas & perlengkapan","Kemampuan penerapan di pekerjaan"]`
	}
	sched := &domain.TrainingSchedule{
		Year:                      year,
		Title:                     title,
		Category:                  strings.TrimSpace(dto.Category),
		TrainerName:               strings.TrimSpace(dto.TrainerName),
		Organizer:                 strings.TrimSpace(dto.Organizer),
		StartDate:                 strings.TrimSpace(dto.StartDate),
		EndDate:                   strings.TrimSpace(dto.EndDate),
		Location:                  strings.TrimSpace(dto.Location),
		TargetDepartment:          strings.TrimSpace(dto.TargetDepartment),
		Description:               strings.TrimSpace(dto.Description),
		QuestionnaireTemplateJSON: tmpl,
		Status:                    status,
	}
	if err := s.hrisRepo.CreateTrainingSchedule(ctx, sched); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat jadwal training")
	}
	return sched, nil
}

func (s *HRISService) UpdateTrainingSchedule(ctx context.Context, id uuid.UUID, dto SaveTrainingScheduleDTO) (*domain.TrainingSchedule, error) {
	sched, err := s.hrisRepo.GetTrainingScheduleByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	if sched == nil {
		return nil, apperrors.NewNotFound("Jadwal training tidak ditemukan")
	}
	if strings.TrimSpace(dto.Title) != "" {
		sched.Title = strings.TrimSpace(dto.Title)
	}
	if dto.Year > 2000 {
		sched.Year = dto.Year
	}
	if strings.TrimSpace(dto.StartDate) != "" {
		sched.StartDate = strings.TrimSpace(dto.StartDate)
	}
	if strings.TrimSpace(dto.EndDate) != "" {
		sched.EndDate = strings.TrimSpace(dto.EndDate)
	}
	sched.Category = strings.TrimSpace(dto.Category)
	sched.TrainerName = strings.TrimSpace(dto.TrainerName)
	sched.Organizer = strings.TrimSpace(dto.Organizer)
	sched.Location = strings.TrimSpace(dto.Location)
	sched.TargetDepartment = strings.TrimSpace(dto.TargetDepartment)
	sched.Description = strings.TrimSpace(dto.Description)
	if strings.TrimSpace(dto.QuestionnaireTemplateJSON) != "" {
		sched.QuestionnaireTemplateJSON = strings.TrimSpace(dto.QuestionnaireTemplateJSON)
	}
	if strings.TrimSpace(dto.Status) != "" {
		sched.Status = strings.ToUpper(strings.TrimSpace(dto.Status))
	}
	if err := s.hrisRepo.UpdateTrainingSchedule(ctx, sched); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui jadwal training")
	}
	return sched, nil
}

func (s *HRISService) DeleteTrainingSchedule(ctx context.Context, id uuid.UUID) error {
	if err := s.hrisRepo.DeleteTrainingSchedule(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus jadwal training")
	}
	return nil
}

func (s *HRISService) ListTrainingSchedules(ctx context.Context, year int) ([]domain.TrainingSchedule, error) {
	items, err := s.hrisRepo.ListTrainingSchedules(ctx, year)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	return items, nil
}

func (s *HRISService) GetTrainingSchedule(ctx context.Context, id uuid.UUID) (*domain.TrainingSchedule, error) {
	sched, err := s.hrisRepo.GetTrainingScheduleByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	if sched == nil {
		return nil, apperrors.NewNotFound("Jadwal training tidak ditemukan")
	}
	return sched, nil
}

func (s *HRISService) AssignTrainingParticipants(ctx context.Context, scheduleID uuid.UUID, dto AssignParticipantsDTO) (*domain.TrainingSchedule, error) {
	sched, err := s.hrisRepo.GetTrainingScheduleByID(ctx, scheduleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	if sched == nil {
		return nil, apperrors.NewNotFound("Jadwal training tidak ditemukan")
	}
	parts := make([]domain.TrainingParticipant, 0, len(dto.EmployeeIDs))
	seen := make(map[uuid.UUID]bool, len(dto.EmployeeIDs))
	for _, eid := range dto.EmployeeIDs {
		if eid == uuid.Nil || seen[eid] {
			continue
		}
		seen[eid] = true
		emp, err := s.hrmRepo.GetEmployeeByID(ctx, eid)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat karyawan")
		}
		if emp == nil {
			continue
		}
		parts = append(parts, domain.TrainingParticipant{
			TrainingScheduleID: scheduleID,
			EmployeeID:         emp.ID,
			EmployeeName:       emp.Name,
			Department:         emp.Department,
			AttendanceStatus:   "REGISTERED",
		})
	}
	if err := s.hrisRepo.ReplaceTrainingParticipants(ctx, scheduleID, parts); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan daftar peserta training")
	}
	return s.hrisRepo.GetTrainingScheduleByID(ctx, scheduleID)
}

func (s *HRISService) GetMyTrainingSchedules(ctx context.Context, userID uuid.UUID, email string) ([]domain.TrainingSchedule, error) {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat profil karyawan")
	}
	if emp == nil {
		return []domain.TrainingSchedule{}, nil
	}
	items, err := s.hrisRepo.ListTrainingSchedulesForEmployee(ctx, emp.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar training saya")
	}
	return items, nil
}

func (s *HRISService) SubmitTrainingEvaluation(ctx context.Context, callerUserID uuid.UUID, callerEmail string, isSelfService bool, dto SubmitTrainingEvaluationDTO) (*domain.TrainingEvaluation, error) {
	sched, err := s.hrisRepo.GetTrainingScheduleByID(ctx, dto.TrainingScheduleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	if sched == nil {
		return nil, apperrors.NewNotFound("Jadwal training tidak ditemukan")
	}

	var emp *domain.Employee
	if isSelfService || dto.EmployeeID == nil {
		emp, err = s.hrisRepo.FindEmployeeByEmailOrUser(ctx, callerUserID, callerEmail)
	} else {
		emp, err = s.hrmRepo.GetEmployeeByID(ctx, *dto.EmployeeID)
	}
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat profil peserta")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Peserta karyawan tidak ditemukan")
	}

	for _, sc := range []float64{dto.ContentScore, dto.TrainerScore, dto.FacilityScore, dto.ApplicabilityScore} {
		if sc < 1 || sc > 5 {
			return nil, apperrors.NewBadRequest("Seluruh skor evaluasi training harus bernilai antara 1 hingga 5")
		}
	}

	existing, err := s.hrisRepo.FindTrainingEvaluation(ctx, sched.ID, emp.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa evaluasi sebelumnya")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("Evaluasi training untuk peserta ini sudah pernah dikirimkan")
	}

	answersBytes, _ := json.Marshal(dto.Answers)
	if len(answersBytes) == 0 || string(answersBytes) == "null" {
		answersBytes = []byte("{}")
	}
	avg := math.Round(((dto.ContentScore+dto.TrainerScore+dto.FacilityScore+dto.ApplicabilityScore)/4.0)*100) / 100
	now := time.Now().UTC()

	ev := &domain.TrainingEvaluation{
		TrainingScheduleID: sched.ID,
		EmployeeID:         emp.ID,
		EmployeeName:       emp.Name,
		SubmittedAt:        now,
		ContentScore:       dto.ContentScore,
		TrainerScore:       dto.TrainerScore,
		FacilityScore:      dto.FacilityScore,
		ApplicabilityScore: dto.ApplicabilityScore,
		AverageScore:       avg,
		AnswersJSON:        string(answersBytes),
		KeyTakeaways:       strings.TrimSpace(dto.KeyTakeaways),
		Suggestions:        strings.TrimSpace(dto.Suggestions),
	}
	if err := s.hrisRepo.CreateTrainingEvaluation(ctx, ev); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan evaluasi training")
	}

	if part, _ := s.hrisRepo.GetTrainingParticipant(ctx, sched.ID, emp.ID); part != nil {
		part.EvaluationSubmitted = true
		part.EvaluationSubmittedAt = &now
		part.AttendanceStatus = "ATTENDED"
		_ = s.hrisRepo.UpdateTrainingParticipant(ctx, part)
	}
	return ev, nil
}

func (s *HRISService) ListTrainingEvaluations(ctx context.Context, scheduleID *uuid.UUID) ([]domain.TrainingEvaluation, error) {
	items, err := s.hrisRepo.ListTrainingEvaluations(ctx, scheduleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi training")
	}
	return items, nil
}

func buildScheduleReport(s domain.TrainingSchedule, evals []domain.TrainingEvaluation, includeEvals bool) TrainingScheduleReportDTO {
	rep := TrainingScheduleReportDTO{
		ScheduleID:       s.ID,
		Year:             s.Year,
		Title:            s.Title,
		Category:         s.Category,
		TrainerName:      s.TrainerName,
		StartDate:        s.StartDate,
		EndDate:          s.EndDate,
		Status:           s.Status,
		ParticipantCount: len(s.Participants),
		SubmittedCount:   len(evals),
	}
	if rep.ParticipantCount > 0 {
		rep.CompletionRatePct = math.Round((float64(rep.SubmittedCount)/float64(rep.ParticipantCount))*10000) / 100
	}
	if len(evals) > 0 {
		var c, t, f, a, o float64
		for _, e := range evals {
			c += e.ContentScore
			t += e.TrainerScore
			f += e.FacilityScore
			a += e.ApplicabilityScore
			o += e.AverageScore
		}
		n := float64(len(evals))
		rep.AvgContentScore = math.Round((c/n)*100) / 100
		rep.AvgTrainerScore = math.Round((t/n)*100) / 100
		rep.AvgFacilityScore = math.Round((f/n)*100) / 100
		rep.AvgApplicability = math.Round((a/n)*100) / 100
		rep.AvgOverallScore = math.Round((o/n)*100) / 100
	}
	if includeEvals {
		rep.Evaluations = evals
	}
	return rep
}

func (s *HRISService) GetTrainingReportSummary(ctx context.Context, year int) (*TrainingReportSummaryDTO, error) {
	schedules, err := s.hrisRepo.ListTrainingSchedules(ctx, year)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	allEvals, err := s.hrisRepo.ListTrainingEvaluations(ctx, nil)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi training")
	}
	bySched := make(map[uuid.UUID][]domain.TrainingEvaluation)
	for _, ev := range allEvals {
		bySched[ev.TrainingScheduleID] = append(bySched[ev.TrainingScheduleID], ev)
	}

	summary := &TrainingReportSummaryDTO{
		TotalSchedules: len(schedules),
		Schedules:      make([]TrainingScheduleReportDTO, 0, len(schedules)),
	}
	var scoreSum float64
	var scoreCount int
	for _, sc := range schedules {
		evals := bySched[sc.ID]
		rep := buildScheduleReport(sc, evals, false)
		summary.TotalParticipants += rep.ParticipantCount
		summary.TotalSubmitted += rep.SubmittedCount
		for _, e := range evals {
			scoreSum += e.AverageScore
			scoreCount++
		}
		summary.Schedules = append(summary.Schedules, rep)
	}
	if summary.TotalParticipants > 0 {
		summary.OverallCompletion = math.Round((float64(summary.TotalSubmitted)/float64(summary.TotalParticipants))*10000) / 100
	}
	if scoreCount > 0 {
		summary.OverallAvgScore = math.Round((scoreSum/float64(scoreCount))*100) / 100
	}
	return summary, nil
}

func (s *HRISService) GetTrainingScheduleReport(ctx context.Context, scheduleID uuid.UUID) (*TrainingScheduleReportDTO, error) {
	sched, err := s.hrisRepo.GetTrainingScheduleByID(ctx, scheduleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat jadwal training")
	}
	if sched == nil {
		return nil, apperrors.NewNotFound("Jadwal training tidak ditemukan")
	}
	evals, err := s.hrisRepo.ListTrainingEvaluations(ctx, &scheduleID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat evaluasi training")
	}
	rep := buildScheduleReport(*sched, evals, true)
	return &rep, nil
}

// ── Employee Requisitions ────────────────────────────────────────────────────

func (s *HRISService) CreateRequisition(ctx context.Context, dto SaveRequisitionDTO) (*domain.EmployeeRequisition, error) {
	dept := strings.TrimSpace(dto.Department)
	pos := strings.TrimSpace(dto.PositionTitle)
	if dept == "" || pos == "" {
		return nil, apperrors.NewBadRequest("Departemen dan jabatan yang dibutuhkan wajib diisi")
	}
	hc := dto.HeadcountNeeded
	if hc <= 0 {
		hc = 1
	}
	cs := strings.ToUpper(strings.TrimSpace(dto.ContractStatusRequested))
	if cs == "" {
		cs = domain.ContractProbation3M
	}
	reason := strings.ToUpper(strings.TrimSpace(dto.ReasonType))
	if reason == "" {
		reason = "NEW_POSITION"
	}
	prio := strings.ToUpper(strings.TrimSpace(dto.Priority))
	if prio == "" {
		prio = "NORMAL"
	}
	status := strings.ToUpper(strings.TrimSpace(dto.Status))
	if status == "" {
		status = "SUBMITTED"
	}

	cnt, _ := s.hrisRepo.CountRequisitions(ctx)
	reqNo := fmt.Sprintf("REQ-HR-%d-%03d", time.Now().Year(), cnt+1)
	uid := actor.UserIDFrom(ctx)
	var reqUID *uuid.UUID
	if uid != uuid.Nil {
		reqUID = &uid
	}

	req := &domain.EmployeeRequisition{
		RequisitionNumber:       reqNo,
		RequesterUserID:         reqUID,
		RequesterName:           actor.DisplayNameFrom(ctx),
		Department:              dept,
		PositionTitle:           pos,
		HeadcountNeeded:         hc,
		ContractStatusRequested: cs,
		ReasonType:              reason,
		ReasonDetail:            strings.TrimSpace(dto.ReasonDetail),
		MinEducation:            strings.TrimSpace(dto.MinEducation),
		RequiredSkills:          strings.TrimSpace(dto.RequiredSkills),
		ProposedJobdesc:         strings.TrimSpace(dto.ProposedJobdesc),
		TargetJoinDate:          strings.TrimSpace(dto.TargetJoinDate),
		Priority:                prio,
		Status:                  status,
	}
	if err := s.hrisRepo.CreateRequisition(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan permohonan karyawan baru")
	}
	return req, nil
}

func (s *HRISService) UpdateRequisition(ctx context.Context, id uuid.UUID, dto SaveRequisitionDTO) (*domain.EmployeeRequisition, error) {
	req, err := s.hrisRepo.GetRequisitionByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat permohonan karyawan")
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permohonan karyawan tidak ditemukan")
	}
	if req.Status == "APPROVED" || req.Status == "FULFILLED" {
		return nil, apperrors.NewBadRequest("Permohonan yang sudah disetujui/dipenuhi tidak dapat diubah")
	}
	if strings.TrimSpace(dto.Department) != "" {
		req.Department = strings.TrimSpace(dto.Department)
	}
	if strings.TrimSpace(dto.PositionTitle) != "" {
		req.PositionTitle = strings.TrimSpace(dto.PositionTitle)
	}
	if dto.HeadcountNeeded > 0 {
		req.HeadcountNeeded = dto.HeadcountNeeded
	}
	if strings.TrimSpace(dto.ContractStatusRequested) != "" {
		req.ContractStatusRequested = strings.ToUpper(strings.TrimSpace(dto.ContractStatusRequested))
	}
	if strings.TrimSpace(dto.ReasonType) != "" {
		req.ReasonType = strings.ToUpper(strings.TrimSpace(dto.ReasonType))
	}
	req.ReasonDetail = strings.TrimSpace(dto.ReasonDetail)
	req.MinEducation = strings.TrimSpace(dto.MinEducation)
	req.RequiredSkills = strings.TrimSpace(dto.RequiredSkills)
	req.ProposedJobdesc = strings.TrimSpace(dto.ProposedJobdesc)
	req.TargetJoinDate = strings.TrimSpace(dto.TargetJoinDate)
	if strings.TrimSpace(dto.Priority) != "" {
		req.Priority = strings.ToUpper(strings.TrimSpace(dto.Priority))
	}
	if strings.TrimSpace(dto.Status) != "" {
		req.Status = strings.ToUpper(strings.TrimSpace(dto.Status))
	}
	if err := s.hrisRepo.UpdateRequisition(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui permohonan karyawan")
	}
	return req, nil
}

func (s *HRISService) ReviewRequisition(ctx context.Context, id uuid.UUID, dto ReviewRequisitionDTO) (*domain.EmployeeRequisition, error) {
	req, err := s.hrisRepo.GetRequisitionByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat permohonan karyawan")
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permohonan karyawan tidak ditemukan")
	}
	decision := strings.ToUpper(strings.TrimSpace(dto.Decision))
	switch decision {
	case "APPROVED", "REJECTED", "FULFILLED":
	default:
		return nil, apperrors.NewBadRequest("Keputusan harus APPROVED, REJECTED, atau FULFILLED")
	}
	now := time.Now().UTC()
	req.Status = decision
	req.ReviewedBy = actor.DisplayNameFrom(ctx)
	req.ReviewedAt = &now
	req.ReviewNotes = strings.TrimSpace(dto.ReviewNotes)
	if err := s.hrisRepo.UpdateRequisition(ctx, req); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan review permohonan karyawan")
	}
	return req, nil
}

func (s *HRISService) ListRequisitions(ctx context.Context, status string) ([]domain.EmployeeRequisition, error) {
	items, err := s.hrisRepo.ListRequisitions(ctx, strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar permohonan karyawan")
	}
	return items, nil
}

func (s *HRISService) GetRequisition(ctx context.Context, id uuid.UUID) (*domain.EmployeeRequisition, error) {
	req, err := s.hrisRepo.GetRequisitionByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat permohonan karyawan")
	}
	if req == nil {
		return nil, apperrors.NewNotFound("Permohonan karyawan tidak ditemukan")
	}
	return req, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
