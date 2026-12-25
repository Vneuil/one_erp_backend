package application

import (
	"context"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

// skuRepo is an in-memory product + category store that implements the generated-SKU contract.
type skuRepo struct {
	domain.ProductRepository
	products   map[uuid.UUID]*domain.Product
	categories []domain.ProductCategory
}

func newSKURepo() *skuRepo {
	return &skuRepo{products: map[uuid.UUID]*domain.Product{}}
}

func (r *skuRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Product, error) {
	return r.products[id], nil
}
func (r *skuRepo) ListCategories(context.Context) ([]domain.ProductCategory, error) {
	return r.categories, nil
}
func (r *skuRepo) CreateCategory(_ context.Context, c *domain.ProductCategory) error {
	c.ID = uuid.New()
	r.categories = append(r.categories, *c)
	return nil
}
func (r *skuRepo) CreateWithGeneratedSKU(_ context.Context, p *domain.Product, prefix string) error {
	var existing []string
	for _, q := range r.products {
		existing = append(existing, q.SKU)
	}
	p.SKU = domain.NextSKU(prefix, existing)
	p.ID = uuid.New()
	r.products[p.ID] = p
	return nil
}
func (r *skuRepo) Update(_ context.Context, p *domain.Product) error {
	r.products[p.ID] = p
	return nil
}

func newSKUUseCase(repo *skuRepo) *productUseCase {
	uc := NewProductUseCase(repo).(*productUseCase)
	uc.now = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }
	return uc
}

// twoLevels is Gula > Semut and Bahan > Cair > Minyak, plus Kemasan without sub categories.
func twoLevels() []domain.ProductCategory {
	cat := func(name, code string, parent *uuid.UUID) domain.ProductCategory {
		c := domain.ProductCategory{Name: name, Code: code, ParentID: parent}
		c.ID = uuid.New()
		return c
	}
	gula, bahan := cat("Gula", "GL", nil), cat("Bahan", "BHN", nil)
	cair := cat("Cair", "CR", &bahan.ID)
	return []domain.ProductCategory{gula, cat("Semut", "SMT", &gula.ID), cat("Cetak", "CTK", &gula.ID), bahan, cair, cat("Minyak", "MYK", &cair.ID), cat("Kemasan", "KMS", nil)}
}

func TestProductCodeIsGeneratedFromBothCategoriesAndDate(t *testing.T) {
	ctx := context.Background()
	repo := newSKURepo()
	repo.categories = twoLevels()
	uc := newSKUUseCase(repo)
	create := func(category, sub string) string {
		t.Helper()
		p, err := uc.Create(ctx, CreateProductDTO{SKU: "TYPED-BY-USER", Name: "X", Category: category, SubCategory: sub})
		if err != nil {
			t.Fatal(err)
		}
		return p.SKU
	}
	for _, c := range []struct{ category, sub, want string }{
		{"Gula", "Semut", "GL-SMT-20261221-00001"},
		{"gula", "semut", "GL-SMT-20261221-00002"},
		{"Gula", "Cetak", "GL-CTK-20261221-00001"},
		{"Bahan", "Minyak", "BHN-MYK-20261221-00001"}, // a third level counts too
		{"Kemasan", "", "KMS-20261221-00001"},         // no sub categories, no middle part
	} {
		if got := create(c.category, c.sub); got != c.want {
			t.Errorf("%s/%s: sku = %q, want %q", c.category, c.sub, got, c.want)
		}
	}
}

func TestProductCreateChecksClassification(t *testing.T) {
	repo := newSKURepo()
	repo.categories = twoLevels()
	uc := newSKUUseCase(repo)
	ctx := context.Background()
	for name, dto := range map[string]CreateProductDTO{
		"Kategori is required":               {Name: "X"},
		"Kategori 2 is required":             {Name: "X", Category: "Gula"},
		"Kategori 2 must be a child":         {Name: "X", Category: "Gula", SubCategory: "Minyak"},
		"category without children takes no": {Name: "X", Category: "Kemasan", SubCategory: "Semut"},
		"unknown product type":               {Name: "X", Category: "Kemasan", ProductType: "lain"},
	} {
		if _, err := uc.Create(ctx, dto); err == nil {
			t.Error(name)
		}
	}
	p, err := uc.Create(ctx, CreateProductDTO{Name: "Kalibrasi", Category: "Kemasan", ProductType: "Jasa"})
	if err != nil || p.ProductType != "jasa" {
		t.Fatalf("service: %+v %v", p, err)
	}
}

func TestProductCodeAndClassificationAreProtectedOnUpdate(t *testing.T) {
	repo := newSKURepo()
	repo.categories = twoLevels()
	uc := newSKUUseCase(repo)
	ctx := context.Background()
	p, err := uc.Create(ctx, CreateProductDTO{Name: "Minyak", Category: "Gula", SubCategory: "Semut"})
	if err != nil {
		t.Fatal(err)
	}
	orig := p.SKU

	sku, cat, sub := "HACKED", "Bahan", "Minyak"
	staff := actor.WithRoles(ctx, []string{"staff"})
	if _, err := uc.Update(staff, p.ID, UpdateProductDTO{Category: &cat, SubCategory: &sub}); err == nil {
		t.Fatal("staff must not change the category")
	}
	// staff may still edit other fields; the SKU never changes
	name := "Minyak Kelapa"
	res, err := uc.Update(staff, p.ID, UpdateProductDTO{SKU: &sku, Name: &name})
	if err != nil || res.SKU != orig || res.Name != name {
		t.Fatalf("staff edit: %+v %v", res, err)
	}
	admin := actor.WithRoles(ctx, []string{"admin"})
	if _, err := uc.Update(admin, p.ID, UpdateProductDTO{Category: &cat}); err == nil {
		t.Fatal("the old Kategori 2 does not belong to the new Kategori")
	}
	res, err = uc.Update(admin, p.ID, UpdateProductDTO{Category: &cat, SubCategory: &sub})
	if err != nil || res.Category != cat || res.SubCategory != sub || res.SKU != orig {
		t.Fatalf("admin edit: %+v %v", res, err)
	}
}

func TestCategoryCodes(t *testing.T) {
	repo := newSKURepo()
	uc := newSKUUseCase(repo)
	ctx := context.Background()

	c, err := uc.CreateCategory(ctx, CreateCategoryDTO{Name: "Gula Semut", Code: "gs"})
	if err != nil || c.Code != "GS" {
		t.Fatalf("explicit code: %+v %v", c, err)
	}
	if _, err := uc.CreateCategory(ctx, CreateCategoryDTO{Name: "Gula Sirup", Code: "GS"}); err == nil {
		t.Fatal("a code already used by another category must be refused")
	}
	if _, err := uc.CreateCategory(ctx, CreateCategoryDTO{Name: "Bad", Code: "TOO-LONG!"}); err == nil {
		t.Fatal("an invalid code must be refused")
	}
	d, err := uc.CreateCategory(ctx, CreateCategoryDTO{Name: "Raw Material"})
	if err != nil || d.Code != "RM" {
		t.Fatalf("derived code: %+v %v", d, err)
	}

	for in, want := range map[string]string{"Electronics": "ELE", "WIP / Setengah Jadi": "WSJ", "Kemasan": "KEM", "": "XX"} {
		if got := domain.DeriveCategoryCode(in); got != want {
			t.Errorf("DeriveCategoryCode(%q) = %q, want %q", in, got, want)
		}
	}
}
