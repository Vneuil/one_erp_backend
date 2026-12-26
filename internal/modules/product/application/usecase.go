package application

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type ProductUseCase interface {
	Create(ctx context.Context, dto CreateProductDTO) (*ProductResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ProductResponseDTO, error)
	List(ctx context.Context, query types.PaginationQuery) ([]ProductResponseDTO, types.PaginationMeta, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateProductDTO) (*ProductResponseDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
	SeedInitialData(ctx context.Context) error

	CreateCategory(ctx context.Context, dto CreateCategoryDTO) (*CategoryResponseDTO, error)
	ListCategories(ctx context.Context) ([]CategoryResponseDTO, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, dto UpdateCategoryDTO) (*CategoryResponseDTO, error)
	DeleteCategory(ctx context.Context, id uuid.UUID) error

	CreateUnit(ctx context.Context, dto CreateUnitDTO) (*UnitResponseDTO, error)
	ListUnits(ctx context.Context) ([]UnitResponseDTO, error)
	UpdateUnit(ctx context.Context, id uuid.UUID, dto UpdateUnitDTO) (*UnitResponseDTO, error)
	DeleteUnit(ctx context.Context, id uuid.UUID) error

	CreateCertification(ctx context.Context, dto CreateCertificationDTO) (*CertificationResponseDTO, error)
	ListCertifications(ctx context.Context) ([]CertificationResponseDTO, error)
	UpdateCertification(ctx context.Context, id uuid.UUID, dto UpdateCertificationDTO) (*CertificationResponseDTO, error)
	DeleteCertification(ctx context.Context, id uuid.UUID) error
}

type productUseCase struct {
	repo domain.ProductRepository
	now  func() time.Time
}

func NewProductUseCase(repo domain.ProductRepository) ProductUseCase {
	return &productUseCase{repo: repo, now: jakartaNow}
}

// jakartaNow is "today" for the date part of a product code: the day the product enters the system, in Manna's timezone.
func jakartaNow() time.Time {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return time.Now().In(loc)
	}
	return time.Now()
}

// categoryCodes checks Kategori 2 against the category master and returns the codes
// that start the product code. A category with sub categories requires one of them
// (any level below it); a category without sub categories takes none.
func (uc *productUseCase) categoryCodes(ctx context.Context, category, subCategory string) (string, string, error) {
	items, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return "", "", apperrors.NewInternal(err, "Failed to look up the category code")
	}
	code := ""
	under := map[uuid.UUID]bool{}
	for _, c := range items {
		if strings.EqualFold(strings.TrimSpace(c.Name), category) {
			under[c.ID] = true
			if c.Code != "" {
				code = strings.ToUpper(c.Code)
			}
		}
	}
	if code == "" {
		code = domain.DeriveCategoryCode(category)
	}

	hasChildren, subCode := false, ""
	// Categories nest at most MaxCategoryDepth levels, so this many passes reach every descendant.
	for level := 1; level < domain.MaxCategoryDepth; level++ {
		next := map[uuid.UUID]bool{}
		for _, c := range items {
			if c.ParentID == nil || !under[*c.ParentID] {
				continue
			}
			hasChildren = true
			next[c.ID] = true
			if subCategory != "" && subCode == "" && strings.EqualFold(strings.TrimSpace(c.Name), subCategory) {
				if subCode = strings.ToUpper(c.Code); subCode == "" {
					subCode = domain.DeriveCategoryCode(subCategory)
				}
			}
		}
		under = next
	}

	switch {
	case subCategory == "" && hasChildren:
		return "", "", apperrors.NewBadRequest("Sub-kategori wajib dipilih")
	case subCategory != "" && subCode == "":
		return "", "", apperrors.NewBadRequest("Sub-kategori tidak termasuk dalam kategori " + category)
	}
	return code, subCode, nil
}

func normalizeProductType(v string) (string, error) {
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case "":
		return "barang", nil
	case "barang", "jasa":
		return v, nil
	}
	return "", apperrors.NewBadRequest("Jenis produk harus barang atau jasa")
}

func (uc *productUseCase) Create(ctx context.Context, dto CreateProductDTO) (*ProductResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	category := strings.TrimSpace(dto.Category)
	if name == "" {
		return nil, apperrors.NewBadRequest("Name is required")
	}
	if category == "" {
		return nil, apperrors.NewBadRequest("Kategori wajib dipilih")
	}
	kind, err := normalizeProductType(dto.ProductType)
	if err != nil {
		return nil, err
	}
	subCategory := strings.TrimSpace(dto.SubCategory)
	// The product code is generated, never typed: <Kategori>-<Kategori 2>-<yyyymmdd>-<5 digit>.
	catCode, subCode, err := uc.categoryCodes(ctx, category, subCategory)
	if err != nil {
		return nil, err
	}
	prefix := domain.SKUPrefix(catCode, subCode, uc.now())

	status := dto.Status
	if status == "" {
		if dto.Stock > 10 {
			status = "in_stock"
		} else if dto.Stock > 0 {
			status = "low_stock"
		} else {
			status = "out_of_stock"
		}
	}

	variantOf, variantLabel, err := uc.checkVariant(ctx, uuid.Nil, dto.VariantOf, dto.VariantLabel)
	if err != nil {
		return nil, err
	}

	currency := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if currency == "" {
		currency = "IDR"
	}
	certifications := strings.TrimSpace(dto.Certifications)
	organicType := strings.TrimSpace(dto.OrganicType)
	if organicType == "" {
		upperCert := strings.ToUpper(certifications)
		if strings.Contains(upperCert, "EU") ||
			strings.Contains(upperCert, "USDA") ||
			strings.Contains(upperCert, "COR") ||
			strings.Contains(upperCert, "ORGANIC") ||
			strings.Contains(upperCert, "ORGANIK") {
			organicType = "Organic"
		} else {
			organicType = "Natural"
		}
	}

	if dto.Density != 0 {
		if err := requireDensityAccess(ctx); err != nil {
			return nil, err
		}
	}

	product := &domain.Product{
		VariantOf:        variantOf,
		VariantLabel:     variantLabel,
		Barcode:          strings.TrimSpace(dto.Barcode),
		Name:             name,
		Category:         category,
		SubCategory:      subCategory,
		ProductType:      kind,
		Unit:             dto.Unit,
		Stock:            dto.Stock,
		CostPrice:        dto.CostPrice,
		SellingPrice:     dto.SellingPrice,
		Currency:         currency,
		Status:           status,
		Grade:            strings.TrimSpace(dto.Grade),
		SafetyStock:      dto.SafetyStock,
		Density:          dto.Density,
		PurchaseUnit:     strings.TrimSpace(dto.PurchaseUnit),
		PurchaseUnitSize: dto.PurchaseUnitSize,
		OrganicType:      organicType,
		Certifications:   certifications,
		DimensionLength:  dto.DimensionLength,
		DimensionWidth:   dto.DimensionWidth,
		DimensionHeight:  dto.DimensionHeight,
		PackagingType:    strings.TrimSpace(dto.PackagingType),
		PackagingSpec:    strings.TrimSpace(dto.PackagingSpec),
		HSCode:           strings.TrimSpace(dto.HSCode),
		CountryOfOrigin:  strings.TrimSpace(dto.CountryOfOrigin),
		Remarks:          strings.TrimSpace(dto.Remarks),
	}

	if err := uc.repo.CreateWithGeneratedSKU(ctx, product, prefix); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create product")
	}

	return ToProductResponse(product), nil
}

func (uc *productUseCase) GetByID(ctx context.Context, id uuid.UUID) (*ProductResponseDTO, error) {
	product, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve product")
	}
	if product == nil {
		return nil, apperrors.NewNotFound("Product not found")
	}
	return ToProductResponse(product), nil
}

func (uc *productUseCase) List(ctx context.Context, query types.PaginationQuery) ([]ProductResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	products, total, err := uc.repo.List(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list products")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToProductResponseList(products), meta, nil
}

func (uc *productUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateProductDTO) (*ProductResponseDTO, error) {
	product, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get product")
	}
	if product == nil {
		return nil, apperrors.NewNotFound("Product not found")
	}

	// The product code (SKU) is system-generated and never changes; dto.SKU is ignored.
	if dto.Barcode != nil {
		barcode := strings.TrimSpace(*dto.Barcode)
		if len(barcode) > 100 {
			return nil, apperrors.NewBadRequest("Barcode must be at most 100 characters")
		}
		product.Barcode = barcode
	}
	if dto.Name != nil {
		product.Name = *dto.Name
	}
	// The classification (Kategori / Kategori 2) is what the product code was built from,
	// so only a product approver may change it.
	category, subCategory := product.Category, product.SubCategory
	if dto.Category != nil {
		category = strings.TrimSpace(*dto.Category)
	}
	if dto.SubCategory != nil {
		subCategory = strings.TrimSpace(*dto.SubCategory)
	}
	if category != product.Category || subCategory != product.SubCategory {
		if err := requireClassificationAccess(ctx); err != nil {
			return nil, err
		}
		if _, _, err := uc.categoryCodes(ctx, category, subCategory); err != nil {
			return nil, err
		}
		product.Category, product.SubCategory = category, subCategory
	}
	if dto.ProductType != nil {
		kind, err := normalizeProductType(*dto.ProductType)
		if err != nil {
			return nil, err
		}
		product.ProductType = kind
	}
	if dto.Unit != nil {
		product.Unit = *dto.Unit
	}
	if dto.Stock != nil {
		product.Stock = *dto.Stock
	}
	if dto.CostPrice != nil {
		product.CostPrice = *dto.CostPrice
	}
	if dto.SellingPrice != nil {
		product.SellingPrice = *dto.SellingPrice
	}
	if dto.Status != nil {
		product.Status = *dto.Status
	}
	if dto.Grade != nil {
		product.Grade = strings.TrimSpace(*dto.Grade)
	}
	if dto.SafetyStock != nil {
		product.SafetyStock = *dto.SafetyStock
	}
	if dto.Density != nil && *dto.Density != product.Density {
		if err := requireDensityAccess(ctx); err != nil {
			return nil, err
		}
		product.Density = *dto.Density
	}
	if dto.PurchaseUnit != nil {
		product.PurchaseUnit = strings.TrimSpace(*dto.PurchaseUnit)
	}
	if dto.PurchaseUnitSize != nil {
		product.PurchaseUnitSize = *dto.PurchaseUnitSize
	}
	if dto.OrganicType != nil {
		product.OrganicType = strings.TrimSpace(*dto.OrganicType)
	}
	if dto.Currency != nil {
		c := strings.ToUpper(strings.TrimSpace(*dto.Currency))
		if c == "" {
			c = "IDR"
		}
		product.Currency = c
	}
	if dto.Certifications != nil {
		product.Certifications = strings.TrimSpace(*dto.Certifications)
		upperCert := strings.ToUpper(product.Certifications)
		if product.OrganicType == "" || product.OrganicType == "Natural" || product.OrganicType == "Organic" {
			if strings.Contains(upperCert, "EU") ||
				strings.Contains(upperCert, "USDA") ||
				strings.Contains(upperCert, "COR") ||
				strings.Contains(upperCert, "ORGANIC") ||
				strings.Contains(upperCert, "ORGANIK") {
				product.OrganicType = "Organic"
			}
		}
	}
	if dto.DimensionLength != nil {
		product.DimensionLength = *dto.DimensionLength
	}
	if dto.DimensionWidth != nil {
		product.DimensionWidth = *dto.DimensionWidth
	}
	if dto.DimensionHeight != nil {
		product.DimensionHeight = *dto.DimensionHeight
	}
	if dto.PackagingType != nil {
		product.PackagingType = strings.TrimSpace(*dto.PackagingType)
	}
	if dto.PackagingSpec != nil {
		product.PackagingSpec = strings.TrimSpace(*dto.PackagingSpec)
	}
	if dto.HSCode != nil {
		product.HSCode = strings.TrimSpace(*dto.HSCode)
	}
	if dto.CountryOfOrigin != nil {
		product.CountryOfOrigin = strings.TrimSpace(*dto.CountryOfOrigin)
	}
	if dto.Remarks != nil {
		product.Remarks = strings.TrimSpace(*dto.Remarks)
	}
	if dto.VariantOf != nil || dto.VariantLabel != nil {
		of, label := product.VariantOf, product.VariantLabel
		if dto.VariantOf != nil {
			of = dto.VariantOf
			if *of == uuid.Nil {
				of = nil
			}
		}
		if dto.VariantLabel != nil {
			label = *dto.VariantLabel
		}
		product.VariantOf, product.VariantLabel, err = uc.checkVariant(ctx, id, of, label)
		if err != nil {
			return nil, err
		}
	}

	if err := uc.repo.Update(ctx, product); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update product")
	}

	return ToProductResponse(product), nil
}

// Delete removes a product, but only if it is not still referenced by any
// stock level, stock movement, stock transfer, stock opname line, or BOM
// record, mirroring the "block delete if referenced" convention used for
// warehouse deletion in the inventory module.
func (uc *productUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	p, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get product")
	}
	if p == nil {
		return apperrors.NewNotFound("Product not found")
	}
	if n, err := uc.repo.CountVariants(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to check product variants")
	} else if n > 0 {
		return apperrors.NewConflict("Cannot delete a product that still has variants; delete or detach them first")
	}
	referenced, err := uc.repo.HasReferences(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check product references")
	}
	if referenced {
		return apperrors.NewConflict("Cannot delete product with existing stock level, movement, transfer, opname, or BOM records")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete product")
	}
	return nil
}

func (uc *productUseCase) CreateCategory(ctx context.Context, dto CreateCategoryDTO) (*CategoryResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Category name is required")
	}
	parentID, err := uc.resolveCategoryParent(ctx, uuid.Nil, dto.ParentID)
	if err != nil {
		return nil, err
	}
	items, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check category codes")
	}
	// The same category may be listed under another parent (e.g. under both Raw
	// Material and Finished Goods). Products refer to it by name, so reuse its
	// spelling and, when none is typed, its code.
	requested := dto.Code
	for _, c := range items {
		if strings.EqualFold(c.Name, name) {
			name = c.Name
			if strings.TrimSpace(requested) == "" {
				requested = c.Code
			}
			break
		}
	}
	code, explicit, err := categoryCodeFor(requested, name)
	if err != nil {
		return nil, err
	}
	if err := checkCategoryClash(items, nil, name, code, parentID, explicit); err != nil {
		return nil, err
	}
	c := &domain.ProductCategory{Name: name, Code: code, ParentID: parentID}
	if err := uc.repo.CreateCategory(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create category")
	}
	resp := categoryResponse(*c)
	return &resp, nil
}

// resolveCategoryParent validates the chosen parent: it must exist, must not be the
// category itself or one of its children, and the tree stays within MaxCategoryDepth.
func (uc *productUseCase) resolveCategoryParent(ctx context.Context, self uuid.UUID, parent string) (*uuid.UUID, error) {
	if strings.TrimSpace(parent) == "" {
		return nil, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(parent))
	if err != nil {
		return nil, apperrors.NewBadRequest("Kategori induk tidak valid")
	}
	items, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check parent category")
	}
	lineage := domain.CategoryLineage(items, id)
	if len(lineage) == 0 {
		return nil, apperrors.NewBadRequest("Kategori induk tidak ditemukan")
	}
	height := 1
	if self != uuid.Nil {
		for _, a := range lineage {
			if a.ID == self {
				return nil, apperrors.NewBadRequest("Kategori tidak bisa menjadi anak dari dirinya sendiri atau turunannya")
			}
		}
		height = domain.CategoryHeight(items, self)
	}
	if len(lineage)+height > domain.MaxCategoryDepth {
		return nil, apperrors.NewBadRequest("Kategori maksimal 3 tingkat")
	}
	return &id, nil
}

// categoryCodeFor validates an explicit category code, or derives one from the name.
func categoryCodeFor(code, name string) (string, bool, error) {
	if strings.TrimSpace(code) == "" {
		return domain.DeriveCategoryCode(name), false, nil
	}
	c, ok := domain.NormalizeCategoryCode(code)
	if !ok {
		return "", true, apperrors.NewBadRequest("Kode kategori harus 1-5 huruf/angka tanpa spasi, mis. GS")
	}
	return c, true, nil
}

// checkCategoryClash allows a name and code to repeat only together and only under
// different parents. A code shared by two names, or a name with two codes, would make
// the product code ambiguous. skip holds the categories being saved.
func checkCategoryClash(items []domain.ProductCategory, skip map[uuid.UUID]bool, name, code string, parent *uuid.UUID, explicit bool) error {
	for _, c := range items {
		if skip[c.ID] {
			continue
		}
		sameName := strings.EqualFold(c.Name, name)
		sameCode := strings.EqualFold(c.Code, code)
		switch {
		case sameName && sameParent(c.ParentID, parent):
			return apperrors.NewConflict("Kategori " + c.Name + " sudah ada di induk yang sama")
		case sameName && !sameCode:
			return apperrors.NewConflict("Kategori " + c.Name + " sudah ada dengan kode " + c.Code + "; pakai kode yang sama")
		case !sameName && sameCode:
			if explicit {
				return apperrors.NewConflict("Kode kategori " + code + " sudah dipakai kategori " + c.Name)
			}
			return apperrors.NewConflict("Kode kategori otomatis " + code + " sudah dipakai kategori " + c.Name + "; isi kode kategori secara manual")
		}
	}
	return nil
}

func sameParent(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

var defaultCategories = []struct{ Name, Code string }{
	{"Raw Material", "RM"},
	{"Packaging", "PK"},
	{"Finished Goods", "FG"},
	{"WIP / Setengah Jadi", "WIP"},
	{"Consumables", "CS"},
}

func (uc *productUseCase) ListCategories(ctx context.Context) ([]CategoryResponseDTO, error) {
	items, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list categories")
	}
	if len(items) == 0 {
		for _, def := range defaultCategories {
			c := &domain.ProductCategory{Name: def.Name, Code: def.Code}
			_ = uc.repo.CreateCategory(ctx, c)
		}
		items, err = uc.repo.ListCategories(ctx)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list categories after seed")
		}
	}
	return ToCategoryResponseList(items), nil
}

func (uc *productUseCase) UpdateCategory(ctx context.Context, id uuid.UUID, dto UpdateCategoryDTO) (*CategoryResponseDTO, error) {
	c, err := uc.repo.GetCategoryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get category")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Category not found")
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Category name is required")
	}
	oldName, oldCode, oldParent := c.Name, c.Code, c.ParentID
	c.Name = name
	if dto.ParentID != nil {
		parentID, err := uc.resolveCategoryParent(ctx, c.ID, *dto.ParentID)
		if err != nil {
			return nil, err
		}
		c.ParentID = parentID
	}
	// Keep the existing code unless a new one is given; categories that predate codes get one now.
	explicit := false
	if strings.TrimSpace(dto.Code) != "" || c.Code == "" {
		code, typed, err := categoryCodeFor(dto.Code, name)
		if err != nil {
			return nil, err
		}
		c.Code, explicit = code, typed
	}

	var twins []domain.ProductCategory
	if c.Name != oldName || c.Code != oldCode || !sameParent(c.ParentID, oldParent) {
		items, err := uc.repo.ListCategories(ctx)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check category codes")
		}
		// The same category under other parents is renamed and recoded along with
		// this one, because products cannot tell the copies apart.
		group := map[uuid.UUID]bool{c.ID: true}
		for _, t := range items {
			if t.ID != c.ID && strings.EqualFold(t.Name, oldName) && strings.EqualFold(t.Code, oldCode) {
				group[t.ID] = true
				twins = append(twins, t)
			}
		}
		if err := checkCategoryClash(items, group, c.Name, c.Code, c.ParentID, explicit); err != nil {
			return nil, err
		}
		for _, t := range twins {
			if sameParent(t.ParentID, c.ParentID) {
				return nil, apperrors.NewConflict("Kategori " + t.Name + " sudah ada di induk yang sama")
			}
			if err := checkCategoryClash(items, group, c.Name, c.Code, t.ParentID, explicit); err != nil {
				return nil, err
			}
		}
	}

	if err := uc.repo.UpdateCategory(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update category")
	}
	for i := range twins {
		twins[i].Name, twins[i].Code = c.Name, c.Code
		if err := uc.repo.UpdateCategory(ctx, &twins[i]); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update category")
		}
	}
	if oldName != "" && oldName != name {
		_ = uc.repo.UpdateProductCategoryName(ctx, oldName, name)
	}
	resp := categoryResponse(*c)
	return &resp, nil
}

func (uc *productUseCase) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	items, err := uc.repo.ListCategories(ctx)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check sub categories")
	}
	for _, c := range items {
		if c.ParentID != nil && *c.ParentID == id {
			return apperrors.NewConflict("Kategori masih memiliki sub kategori; hapus atau pindahkan sub kategorinya dulu")
		}
	}
	if err := uc.repo.DeleteCategory(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete category")
	}
	return nil
}

var defaultUnits = []struct {
	Name   string
	Symbol string
}{
	{Name: "Kilogram", Symbol: "KG"},
	{Name: "Pieces", Symbol: "Pcs"},
	{Name: "Box", Symbol: "Box"},
	{Name: "Roll", Symbol: "Roll"},
	{Name: "Unit", Symbol: "Unit"},
	{Name: "Gram", Symbol: "G"},
	{Name: "Liter", Symbol: "L"},
}

func (uc *productUseCase) CreateUnit(ctx context.Context, dto CreateUnitDTO) (*UnitResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Unit name is required")
	}
	u := &domain.UnitOfMeasure{Name: name, Symbol: dto.Symbol}
	if err := uc.repo.CreateUnit(ctx, u); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create unit")
	}
	return &UnitResponseDTO{ID: u.ID, Name: u.Name, Symbol: u.Symbol}, nil
}

func (uc *productUseCase) ListUnits(ctx context.Context) ([]UnitResponseDTO, error) {
	items, err := uc.repo.ListUnits(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list units")
	}
	if len(items) == 0 {
		for _, def := range defaultUnits {
			u := &domain.UnitOfMeasure{Name: def.Name, Symbol: def.Symbol}
			_ = uc.repo.CreateUnit(ctx, u)
		}
		items, err = uc.repo.ListUnits(ctx)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list units after seed")
		}
	}
	return ToUnitResponseList(items), nil
}

func (uc *productUseCase) UpdateUnit(ctx context.Context, id uuid.UUID, dto UpdateUnitDTO) (*UnitResponseDTO, error) {
	u, err := uc.repo.GetUnitByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get unit")
	}
	if u == nil {
		return nil, apperrors.NewNotFound("Unit not found")
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Unit name is required")
	}
	u.Name = name
	u.Symbol = dto.Symbol
	if err := uc.repo.UpdateUnit(ctx, u); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update unit")
	}
	return &UnitResponseDTO{ID: u.ID, Name: u.Name, Symbol: u.Symbol}, nil
}

func (uc *productUseCase) DeleteUnit(ctx context.Context, id uuid.UUID) error {
	if err := uc.repo.DeleteUnit(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete unit")
	}
	return nil
}

func (uc *productUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil // Already seeded
	}

	initial := []CreateProductDTO{
		{
			Name:         "Aluminum Ingot 99.7% A7",
			Category:     "Raw Material",
			Unit:         "KG",
			Stock:        4500,
			CostPrice:    34000,
			SellingPrice: 42000,
			Status:       "in_stock",
		},
		{
			Name:         "Stainless Steel Coil 304 2mm",
			Category:     "Raw Material",
			Unit:         "Roll",
			Stock:        4,
			CostPrice:    18500000,
			SellingPrice: 22000000,
			Status:       "out_of_stock",
		},
		{
			Name:         "Servo Drive Controller 750W",
			Category:     "Electronics",
			Unit:         "Unit",
			Stock:        12,
			CostPrice:    2400000,
			SellingPrice: 3250000,
			Status:       "low_stock",
		},
		{
			Name:         "Automatic Hydraulic Press Machine 50T",
			Category:     "Finished Goods",
			Unit:         "Unit",
			Stock:        8,
			CostPrice:    85000000,
			SellingPrice: 125000000,
			Status:       "in_stock",
		},
		{
			Name:         "Kertas Kraft Roll 125 GSM",
			Category:     "Packaging",
			Unit:         "Roll",
			Stock:        45,
			CostPrice:    650000,
			SellingPrice: 850000,
			Status:       "low_stock",
		},
	}

	for _, item := range initial {
		_, _ = uc.Create(ctx, item)
	}

	// Seed default certifications if none exist
	existingCerts, _ := uc.repo.ListCertifications(ctx)
	if len(existingCerts) == 0 {
		for _, def := range defaultCertifications {
			item := def
			_ = uc.repo.CreateCertification(ctx, &item)
		}
	}

	return nil
}

var defaultCertifications = []domain.Certification{
	{Code: "EU", Name: "EU Organic", Description: "Standar Sertifikasi Organik Uni Eropa (European Union Organic Regulations)", IsActive: true},
	{Code: "USDA", Name: "USDA Organic", Description: "National Organic Program (NOP) Departemen Pertanian Amerika Serikat", IsActive: true},
	{Code: "COR", Name: "Canada Organic Regime (COR)", Description: "Standar Sertifikasi Pangan Organik Kanada", IsActive: true},
	{Code: "SNI", Name: "SNI Organik & Mutu", Description: "Standar Nasional Indonesia untuk Pangan dan Produk Industri", IsActive: true},
	{Code: "Fairtrade", Name: "Fairtrade International", Description: "Sertifikasi Perdagangan Berkeadilan untuk Petani & Pekerja", IsActive: true},
	{Code: "Halal", Name: "Halal (BPJPH / MUI)", Description: "Sertifikasi Halal Resmi Republik Indonesia", IsActive: true},
	{Code: "Kosher", Name: "Kosher Certification", Description: "Sertifikasi Standar Pangan Kosher Internasional", IsActive: true},
}

func validateCertificationDates(validFrom, validUntil string) error {
	if validFrom != "" {
		if _, err := time.Parse("2006-01-02", validFrom); err != nil {
			return apperrors.NewBadRequest("Format tanggal berlaku mulai harus YYYY-MM-DD")
		}
	}
	if validUntil != "" {
		if _, err := time.Parse("2006-01-02", validUntil); err != nil {
			return apperrors.NewBadRequest("Format tanggal berakhir masa berlaku harus YYYY-MM-DD")
		}
	}
	if validFrom != "" && validUntil != "" && validUntil < validFrom {
		return apperrors.NewBadRequest("Tanggal berakhir masa berlaku tidak boleh lebih awal dari tanggal mulai")
	}
	return nil
}

func (uc *productUseCase) ListCertifications(ctx context.Context) ([]CertificationResponseDTO, error) {
	items, err := uc.repo.ListCertifications(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list certifications")
	}
	if len(items) == 0 {
		for _, def := range defaultCertifications {
			item := def
			_ = uc.repo.CreateCertification(ctx, &item)
		}
		items, err = uc.repo.ListCertifications(ctx)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list certifications after seed")
		}
	}
	return ToCertificationResponseList(items), nil
}

func (uc *productUseCase) CreateCertification(ctx context.Context, dto CreateCertificationDTO) (*CertificationResponseDTO, error) {
	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	name := strings.TrimSpace(dto.Name)
	if code == "" || name == "" {
		return nil, apperrors.NewBadRequest("Certification code and name are required")
	}
	validFrom := strings.TrimSpace(dto.ValidFrom)
	validUntil := strings.TrimSpace(dto.ValidUntil)
	if err := validateCertificationDates(validFrom, validUntil); err != nil {
		return nil, err
	}
	existing, err := uc.repo.GetCertificationByCode(ctx, code)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing certification")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("Certification with this code already exists")
	}
	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}
	c := &domain.Certification{
		Code:           code,
		Name:           name,
		Description:    strings.TrimSpace(dto.Description),
		Attachment:     strings.TrimSpace(dto.Attachment),
		AttachmentName: strings.TrimSpace(dto.AttachmentName),
		IsActive:       isActive,
		ValidFrom:      validFrom,
		ValidUntil:     validUntil,
	}
	if err := uc.repo.CreateCertification(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create certification")
	}
	resp := ToCertificationResponse(c)
	return &resp, nil
}

func (uc *productUseCase) UpdateCertification(ctx context.Context, id uuid.UUID, dto UpdateCertificationDTO) (*CertificationResponseDTO, error) {
	c, err := uc.repo.GetCertificationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get certification")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Certification not found")
	}
	if dto.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*dto.Code))
		if code == "" {
			return nil, apperrors.NewBadRequest("Certification code is required")
		}
		existing, err := uc.repo.GetCertificationByCode(ctx, code)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check existing certification")
		}
		if existing != nil && existing.ID != id {
			return nil, apperrors.NewConflict("Certification with this code already exists")
		}
		c.Code = code
	}
	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		if name == "" {
			return nil, apperrors.NewBadRequest("Certification name is required")
		}
		c.Name = name
	}
	if dto.Description != nil {
		c.Description = strings.TrimSpace(*dto.Description)
	}
	if dto.Attachment != nil {
		c.Attachment = strings.TrimSpace(*dto.Attachment)
	}
	if dto.AttachmentName != nil {
		c.AttachmentName = strings.TrimSpace(*dto.AttachmentName)
	}
	if dto.IsActive != nil {
		c.IsActive = *dto.IsActive
	}
	if dto.ValidFrom != nil {
		c.ValidFrom = strings.TrimSpace(*dto.ValidFrom)
	}
	if dto.ValidUntil != nil {
		c.ValidUntil = strings.TrimSpace(*dto.ValidUntil)
	}
	if err := validateCertificationDates(c.ValidFrom, c.ValidUntil); err != nil {
		return nil, err
	}
	if err := uc.repo.UpdateCertification(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update certification")
	}
	resp := ToCertificationResponse(c)
	return &resp, nil
}

func (uc *productUseCase) DeleteCertification(ctx context.Context, id uuid.UUID) error {
	c, err := uc.repo.GetCertificationByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get certification")
	}
	if c == nil {
		return apperrors.NewNotFound("Certification not found")
	}
	return uc.repo.DeleteCertification(ctx, id)
}

// checkVariant validates a variant link: the base product must exist and be an
// ordinary product itself (variants are one level deep), it cannot be the
// product itself, a product that already has variants cannot become one, and a
// variant needs a label. It returns the cleaned link.
func (uc *productUseCase) checkVariant(ctx context.Context, self uuid.UUID, of *uuid.UUID, label string) (*uuid.UUID, string, error) {
	label = strings.TrimSpace(label)
	if of == nil {
		return nil, "", nil
	}
	if *of == self && self != uuid.Nil {
		return nil, "", apperrors.NewBadRequest("A product cannot be a variant of itself")
	}
	if label == "" || len(label) > 100 {
		return nil, "", apperrors.NewBadRequest("A variant needs a label (e.g. \"Merah / L\"), at most 100 characters")
	}
	base, err := uc.repo.GetByID(ctx, *of)
	if err != nil {
		return nil, "", apperrors.NewInternal(err, "Failed to look up the base product")
	}
	if base == nil {
		return nil, "", apperrors.NewNotFound("Base product not found")
	}
	if base.VariantOf != nil {
		return nil, "", apperrors.NewBadRequest("The base product is itself a variant; pick the original product")
	}
	if self != uuid.Nil {
		n, err := uc.repo.CountVariants(ctx, self)
		if err != nil {
			return nil, "", apperrors.NewInternal(err, "Failed to check existing variants")
		}
		if n > 0 {
			return nil, "", apperrors.NewBadRequest("This product already has variants, so it cannot become a variant")
		}
	}
	return of, label, nil
}

// densityRoles may set a product's density (kg per liter). Per PT Manna, the
// value is constant (VCO 0.9) and only a few people may change it.
var densityRoles = []string{"admin", "superadmin", "owner"}

func requireDensityAccess(ctx context.Context) error {
	return requireProductApprover(ctx, "mengubah densitas", "set a product's density (kg per liter)")
}

// requireClassificationAccess guards the Kategori / Kategori 2 of a product: they
// define the generated product code, so not everyone may change them.
func requireClassificationAccess(ctx context.Context) error {
	return requireProductApprover(ctx, "mengubah Kategori / Sub-kategori produk", "change a product's category or sub-category")
}

func requireProductApprover(ctx context.Context, whatID, whatEN string) error {
	if actor.IsRBACActive(ctx) {
		if actor.CanApproveModule(ctx, "product") {
			return nil
		}
		return apperrors.NewForbidden("Role Anda tidak memiliki izin Approve pada modul Product untuk " + whatID)
	}
	if len(actor.RolesFrom(ctx)) == 0 || actor.HasAnyRole(ctx, densityRoles...) {
		return nil
	}
	return apperrors.NewForbidden("Only an admin may " + whatEN)
}
