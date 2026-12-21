package application

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type CreateCertificationBodyDTO struct {
	Name      string `json:"name"`
	ShortName string `json:"shortName,omitempty"`
	Country   string `json:"country,omitempty"`
	Website   string `json:"website,omitempty"`
	Contact   string `json:"contact,omitempty"`
	Notes     string `json:"notes,omitempty"`
	IsActive  *bool  `json:"isActive,omitempty"`
}

type UpdateCertificationBodyDTO struct {
	Name      *string `json:"name,omitempty"`
	ShortName *string `json:"shortName,omitempty"`
	Country   *string `json:"country,omitempty"`
	Website   *string `json:"website,omitempty"`
	Contact   *string `json:"contact,omitempty"`
	Notes     *string `json:"notes,omitempty"`
	IsActive  *bool   `json:"isActive,omitempty"`
}

type CertificationBodyResponseDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	ShortName string    `json:"shortName,omitempty"`
	Country   string    `json:"country,omitempty"`
	Website   string    `json:"website,omitempty"`
	Contact   string    `json:"contact,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toCertificationBodyResponse(b *domain.CertificationBody) CertificationBodyResponseDTO {
	return CertificationBodyResponseDTO{
		ID: b.ID, Name: b.Name, ShortName: b.ShortName, Country: b.Country, Website: b.Website,
		Contact: b.Contact, Notes: b.Notes, IsActive: b.IsActive, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
	}
}

type CertificationBodyUseCase interface {
	Create(ctx context.Context, dto CreateCertificationBodyDTO) (*CertificationBodyResponseDTO, error)
	List(ctx context.Context) ([]CertificationBodyResponseDTO, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateCertificationBodyDTO) (*CertificationBodyResponseDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type certificationBodyUseCase struct {
	repo domain.CertificationBodyRepository
}

func NewCertificationBodyUseCase(repo domain.CertificationBodyRepository) CertificationBodyUseCase {
	return &certificationBodyUseCase{repo: repo}
}

// defaultCertificationBodies seed the master the first time it is listed so the dropdown is never empty.
var defaultCertificationBodies = []domain.CertificationBody{
	{Name: "LPPOM MUI", ShortName: "LPPOM", Country: "Indonesia", IsActive: true},
	{Name: "BPJPH (Badan Penyelenggara Jaminan Produk Halal)", ShortName: "BPJPH", Country: "Indonesia", IsActive: true},
	{Name: "Control Union", ShortName: "CU", Country: "Belanda", IsActive: true},
	{Name: "Ecocert", ShortName: "Ecocert", Country: "Prancis", IsActive: true},
	{Name: "INOFICE (Indonesian Organic Farming Certification)", ShortName: "INOFICE", Country: "Indonesia", IsActive: true},
	{Name: "BPOM (Badan Pengawas Obat dan Makanan)", ShortName: "BPOM", Country: "Indonesia", IsActive: true},
}

func (uc *certificationBodyUseCase) Create(ctx context.Context, dto CreateCertificationBodyDTO) (*CertificationBodyResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Nama lembaga sertifikasi wajib diisi")
	}
	existing, err := uc.repo.GetByName(ctx, name)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing certification body")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("Lembaga sertifikasi dengan nama ini sudah ada")
	}
	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}
	b := &domain.CertificationBody{
		Name: name, ShortName: strings.TrimSpace(dto.ShortName), Country: strings.TrimSpace(dto.Country),
		Website: strings.TrimSpace(dto.Website), Contact: strings.TrimSpace(dto.Contact),
		Notes: strings.TrimSpace(dto.Notes), IsActive: isActive,
	}
	if err := uc.repo.Create(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create certification body")
	}
	resp := toCertificationBodyResponse(b)
	return &resp, nil
}

func (uc *certificationBodyUseCase) List(ctx context.Context) ([]CertificationBodyResponseDTO, error) {
	items, err := uc.repo.List(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list certification bodies")
	}
	if len(items) == 0 {
		for _, def := range defaultCertificationBodies {
			item := def
			_ = uc.repo.Create(ctx, &item)
		}
		if items, err = uc.repo.List(ctx); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list certification bodies after seed")
		}
	}
	out := make([]CertificationBodyResponseDTO, len(items))
	for i := range items {
		out[i] = toCertificationBodyResponse(&items[i])
	}
	return out, nil
}

func (uc *certificationBodyUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateCertificationBodyDTO) (*CertificationBodyResponseDTO, error) {
	b, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get certification body")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("Lembaga sertifikasi tidak ditemukan")
	}
	oldName := b.Name
	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		if name == "" {
			return nil, apperrors.NewBadRequest("Nama lembaga sertifikasi wajib diisi")
		}
		existing, err := uc.repo.GetByName(ctx, name)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check existing certification body")
		}
		if existing != nil && existing.ID != id {
			return nil, apperrors.NewConflict("Lembaga sertifikasi dengan nama ini sudah ada")
		}
		b.Name = name
	}
	if dto.ShortName != nil {
		b.ShortName = strings.TrimSpace(*dto.ShortName)
	}
	if dto.Country != nil {
		b.Country = strings.TrimSpace(*dto.Country)
	}
	if dto.Website != nil {
		b.Website = strings.TrimSpace(*dto.Website)
	}
	if dto.Contact != nil {
		b.Contact = strings.TrimSpace(*dto.Contact)
	}
	if dto.Notes != nil {
		b.Notes = strings.TrimSpace(*dto.Notes)
	}
	if dto.IsActive != nil {
		b.IsActive = *dto.IsActive
	}
	if err := uc.repo.Update(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update certification body")
	}
	if b.Name != oldName {
		_ = uc.repo.RenameInCertificates(ctx, id, b.Name)
	}
	resp := toCertificationBodyResponse(b)
	return &resp, nil
}

// Delete is blocked while vendor certificates still reference the body; deactivate it instead.
func (uc *certificationBodyUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	b, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get certification body")
	}
	if b == nil {
		return apperrors.NewNotFound("Lembaga sertifikasi tidak ditemukan")
	}
	n, err := uc.repo.CertificatesUsing(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check certificate references")
	}
	if n > 0 {
		return apperrors.NewConflict("Lembaga sertifikasi masih dipakai oleh sertifikat vendor; nonaktifkan saja bila tidak dipakai lagi")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete certification body")
	}
	return nil
}
