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

func TestProductCodeIsGeneratedFromCategoryTypeAndDate(t *testing.T) {
	ctx := context.Background()
	repo := newSKURepo()
	repo.categories = []domain.ProductCategory{{Name: "Gula Semut", Code: "GS"}}
	uc := newSKUUseCase(repo)

	first, err := uc.Create(ctx, CreateProductDTO{SKU: "TYPED-BY-USER", Name: "Gula Semut Curah", Category: "Gula Semut", ItemType: "SJ"})
	if err != nil {
		t.Fatal(err)
	}
	if first.SKU != "GS-SJ-20261221-00001" {
		t.Fatalf("sku = %q, want GS-SJ-20261221-00001 (a typed SKU must be ignored)", first.SKU)
	}
	if first.ItemTypeLabel != "Setengah Jadi" {
		t.Fatalf("label = %q", first.ItemTypeLabel)
	}

	second, _ := uc.Create(ctx, CreateProductDTO{Name: "Gula Semut Halus", Category: "gula semut", ItemType: "Setengah Jadi"})
	if second.SKU != "GS-SJ-20261221-00002" {
		t.Fatalf("second sku = %q, want ...-00002 (category match is case-insensitive, label accepted)", second.SKU)
	}

	// another Kategori 2 starts its own running number
	other, _ := uc.Create(ctx, CreateProductDTO{Name: "Gula Semut Kemas", Category: "Gula Semut", ItemType: "BJ"})
	if other.SKU != "GS-BJ-20261221-00001" {
		t.Fatalf("other sku = %q, want GS-BJ-20261221-00001", other.SKU)
	}

	// a new day starts again at 00001
	uc.now = func() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) }
	next, _ := uc.Create(ctx, CreateProductDTO{Name: "Gula Semut Esok", Category: "Gula Semut", ItemType: "SJ"})
	if next.SKU != "GS-SJ-20261222-00001" {
		t.Fatalf("next-day sku = %q", next.SKU)
	}

	// a category without a code falls back to a derived one
	derived, _ := uc.Create(ctx, CreateProductDTO{Name: "Kardus", Category: "Packaging Dus", ItemType: "KM"})
	if derived.SKU != "PD-KM-20261222-00001" {
		t.Fatalf("derived sku = %q", derived.SKU)
	}
}

func TestProductCreateRequiresBothCategories(t *testing.T) {
	uc := newSKUUseCase(newSKURepo())
	ctx := context.Background()
	if _, err := uc.Create(ctx, CreateProductDTO{Name: "X", ItemType: "BM"}); err == nil {
		t.Fatal("Kategori is required")
	}
	if _, err := uc.Create(ctx, CreateProductDTO{Name: "X", Category: "Raw Material"}); err == nil {
		t.Fatal("Kategori 2 is required")
	}
	if _, err := uc.Create(ctx, CreateProductDTO{Name: "X", Category: "Raw Material", ItemType: "ZZ"}); err == nil {
		t.Fatal("an unknown Kategori 2 must be refused")
	}
}

func TestProductCodeAndClassificationAreProtectedOnUpdate(t *testing.T) {
	repo := newSKURepo()
	uc := newSKUUseCase(repo)
	ctx := context.Background()
	p, err := uc.Create(ctx, CreateProductDTO{Name: "Minyak", Category: "Raw Material", ItemType: "BM"})
	if err != nil {
		t.Fatal(err)
	}
	orig := p.SKU

	sku, cat, typ := "HACKED", "Finished Goods", "BJ"
	staff := actor.WithRoles(ctx, []string{"staff"})
	if _, err := uc.Update(staff, p.ID, UpdateProductDTO{Category: &cat}); err == nil {
		t.Fatal("staff must not change the category")
	}
	if _, err := uc.Update(staff, p.ID, UpdateProductDTO{ItemType: &typ}); err == nil {
		t.Fatal("staff must not change Kategori 2")
	}
	// staff may still edit other fields; the SKU never changes
	name := "Minyak Kelapa"
	res, err := uc.Update(staff, p.ID, UpdateProductDTO{SKU: &sku, Name: &name, Category: &repo.products[p.ID].Category})
	if err != nil || res.SKU != orig || res.Name != name {
		t.Fatalf("staff edit: %+v %v", res, err)
	}
	admin := actor.WithRoles(ctx, []string{"admin"})
	res, err = uc.Update(admin, p.ID, UpdateProductDTO{Category: &cat, ItemType: &typ})
	if err != nil || res.Category != cat || res.ItemType != "BJ" || res.SKU != orig {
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
