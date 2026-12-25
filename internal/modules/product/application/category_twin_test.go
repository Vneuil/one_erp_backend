package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/google/uuid"
)

type twinRepo struct{ *skuRepo }

func (r twinRepo) GetCategoryByID(_ context.Context, id uuid.UUID) (*domain.ProductCategory, error) {
	for _, c := range r.categories {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, nil
}
func (r twinRepo) UpdateCategory(_ context.Context, c *domain.ProductCategory) error {
	for i := range r.categories {
		if r.categories[i].ID == c.ID {
			r.categories[i] = *c
		}
	}
	return nil
}
func (r twinRepo) UpdateProductCategoryName(context.Context, string, string) error { return nil }

func TestCategoryNameAndCodeMayRepeatUnderAnotherParent(t *testing.T) {
	ctx := context.Background()
	rm, fg := uuid.New(), uuid.New()
	repo := twinRepo{newSKURepo()}
	repo.categories = []domain.ProductCategory{{Name: "Raw Material", Code: "RM"}, {Name: "Finished Goods", Code: "FG"}}
	repo.categories[0].ID, repo.categories[1].ID = rm, fg
	uc := NewProductUseCase(repo)
	add := func(name, code string, parent uuid.UUID) (*CategoryResponseDTO, error) {
		return uc.CreateCategory(ctx, CreateCategoryDTO{Name: name, Code: code, ParentID: parent.String()})
	}

	first, err := add("Gula Semut Kelapa Natural", "GSKN", fg)
	if err != nil {
		t.Fatal(err)
	}
	second, err := add("gula semut kelapa natural", "", rm)
	if err != nil {
		t.Fatalf("same category under another parent: %v", err)
	}
	if second.Name != first.Name || second.Code != "GSKN" {
		t.Fatalf("twin = %q/%q", second.Name, second.Code)
	}
	for label, c := range map[string]struct {
		name, code string
		parent     uuid.UUID
	}{
		"same parent":        {first.Name, "GSKN", fg},
		"name, other code":   {first.Name, "XX", uuid.Nil},
		"code, another name": {"Gula Lain", "GSKN", rm},
	} {
		parent := ""
		if c.parent != uuid.Nil {
			parent = c.parent.String()
		}
		if _, err := uc.CreateCategory(ctx, CreateCategoryDTO{Name: c.name, Code: c.code, ParentID: parent}); err == nil {
			t.Errorf("%s: expected a conflict", label)
		}
	}

	moved := fg.String()
	if _, err := uc.UpdateCategory(ctx, second.ID, UpdateCategoryDTO{Name: second.Name, ParentID: &moved}); err == nil {
		t.Error("moving a twin next to the other must fail")
	}
	if _, err := uc.UpdateCategory(ctx, second.ID, UpdateCategoryDTO{Name: "Gula Semut Natural", Code: "GSN"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range repo.categories[2:] {
		if c.Name != "Gula Semut Natural" || c.Code != "GSN" {
			t.Errorf("twins must change together, got %q/%q", c.Name, c.Code)
		}
	}
}
