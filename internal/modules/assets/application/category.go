package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type CategoryDTO struct {
	ID    uuid.UUID `json:"id"`
	Value string    `json:"value"`
	Label string    `json:"label"`
	// AssetCount is the number of assets currently using this category.
	AssetCount int64 `json:"assetCount"`
}

type CategoryAssetDTO struct {
	ID        uuid.UUID `json:"id"`
	AssetCode string    `json:"assetCode"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
}

type CategoryInputDTO struct {
	Label string `json:"label"`
}

func toCategoryDTO(c domain.AssetCategory) CategoryDTO {
	return CategoryDTO{ID: c.ID, Value: c.Value, Label: c.Label}
}

// ensureDefaultCategories seeds the built-in categories the first time the
// table is empty (covers tenants created before categories became editable).
func (uc *assetsUseCase) ensureDefaultCategories(ctx context.Context) ([]domain.AssetCategory, error) {
	list, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	seed := defaultCategories
	if len(list) > 0 {
		// Tables seeded before intangible assets existed only miss that category.
		for _, c := range list {
			if c.Value == intangibleCategoryValue {
				return list, nil
			}
		}
		seed = defaultCategories[len(defaultCategories)-1:]
	}
	for _, d := range seed {
		c := d
		if err := uc.repo.CreateCategory(ctx, &c); err != nil {
			return nil, err
		}
	}
	return uc.repo.ListCategories(ctx)
}

func (uc *assetsUseCase) requireCategory(ctx context.Context, value string) error {
	if _, err := uc.ensureDefaultCategories(ctx); err != nil {
		return err
	}
	c, err := uc.repo.GetCategoryByValue(ctx, value)
	if err != nil {
		return err
	}
	if c == nil {
		return apperrors.NewBadRequest("Kategori aktiva tidak valid: " + value)
	}
	return nil
}

func (uc *assetsUseCase) ListCategories(ctx context.Context) ([]CategoryDTO, error) {
	list, err := uc.ensureDefaultCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CategoryDTO, 0, len(list))
	for _, c := range list {
		d := toCategoryDTO(c)
		n, err := uc.repo.CountAssetsByCategory(ctx, c.Value)
		if err != nil {
			return nil, err
		}
		d.AssetCount = n
		out = append(out, d)
	}
	return out, nil
}

func (uc *assetsUseCase) CreateCategory(ctx context.Context, dto CategoryInputDTO) (*CategoryDTO, error) {
	label := strings.TrimSpace(dto.Label)
	if label == "" {
		return nil, apperrors.NewBadRequest("Nama kategori wajib diisi")
	}
	if len([]rune(label)) > 50 {
		return nil, apperrors.NewBadRequest("Nama kategori maksimal 50 karakter")
	}
	list, err := uc.ensureDefaultCategories(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if strings.EqualFold(c.Value, label) || strings.EqualFold(c.Label, label) {
			return nil, apperrors.NewConflict("Kategori dengan nama tersebut sudah ada")
		}
	}
	c := &domain.AssetCategory{Value: label, Label: label}
	if err := uc.repo.CreateCategory(ctx, c); err != nil {
		return nil, err
	}
	d := toCategoryDTO(*c)
	return &d, nil
}

func (uc *assetsUseCase) UpdateCategory(ctx context.Context, id uuid.UUID, dto CategoryInputDTO) (*CategoryDTO, error) {
	label := strings.TrimSpace(dto.Label)
	if label == "" {
		return nil, apperrors.NewBadRequest("Nama kategori wajib diisi")
	}
	if len([]rune(label)) > 100 {
		return nil, apperrors.NewBadRequest("Nama kategori maksimal 100 karakter")
	}
	c, err := uc.repo.GetCategoryByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Kategori tidak ditemukan")
	}
	list, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range list {
		if o.ID != c.ID && strings.EqualFold(o.Label, label) {
			return nil, apperrors.NewConflict("Kategori dengan nama tersebut sudah ada")
		}
	}
	// Value (the key stored on assets) stays unchanged; only the label is edited.
	c.Label = label
	if err := uc.repo.UpdateCategory(ctx, c); err != nil {
		return nil, err
	}
	d := toCategoryDTO(*c)
	return &d, nil
}

func (uc *assetsUseCase) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	c, err := uc.repo.GetCategoryByID(ctx, id)
	if err != nil {
		return err
	}
	if c == nil {
		return apperrors.NewNotFound("Kategori tidak ditemukan")
	}
	n, err := uc.repo.CountAssetsByCategory(ctx, c.Value)
	if err != nil {
		return err
	}
	if n > 0 {
		return apperrors.NewConflict("Kategori masih digunakan oleh aktiva dan tidak dapat dihapus")
	}
	return uc.repo.DeleteCategory(ctx, id)
}

func (uc *assetsUseCase) ListCategoryAssets(ctx context.Context, id uuid.UUID) ([]CategoryAssetDTO, error) {
	c, err := uc.repo.GetCategoryByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Kategori tidak ditemukan")
	}
	assets, err := uc.repo.ListAssetsByCategory(ctx, c.Value)
	if err != nil {
		return nil, err
	}
	out := make([]CategoryAssetDTO, 0, len(assets))
	for _, a := range assets {
		out = append(out, CategoryAssetDTO{ID: a.ID, AssetCode: a.AssetCode, Name: a.Name, Status: a.Status})
	}
	return out, nil
}
