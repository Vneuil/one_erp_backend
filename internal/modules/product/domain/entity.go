package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Product represents an item in inventory/catalog
type Product struct {
	Barcode string `gorm:"type:varchar(100)" json:"barcode"`
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this product to one business unit within the company
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SKU          string     `gorm:"type:varchar(50);not null;index" json:"sku"`
	Name         string     `gorm:"type:varchar(255);not null" json:"name"`
	Category     string     `gorm:"type:varchar(100);not null" json:"category"`
	// SubCategory is "Kategori 2": a child of Category in the category master.
	SubCategory string `gorm:"type:varchar(100)" json:"subCategory,omitempty"`
	// ProductType tells goods ("barang") from services ("jasa").
	ProductType string `gorm:"type:varchar(10);default:'barang';index" json:"productType"`
	// ItemType is the former fixed Kategori 2 (BM, SJ, BJ, BP, KM), still set on older products.
	ItemType     string     `gorm:"type:varchar(5);index" json:"itemType,omitempty"`
	Unit         string     `gorm:"type:varchar(20);not null" json:"unit"`
	Stock        int        `gorm:"default:0" json:"stock"`
	CostPrice    float64    `gorm:"type:decimal(15,2);default:0" json:"costPrice"`
	SellingPrice float64    `gorm:"type:decimal(15,2);default:0" json:"sellingPrice"`
	Currency     string     `gorm:"type:varchar(10);default:'IDR'" json:"currency,omitempty"`
	Status       string     `gorm:"type:varchar(50);default:'in_stock'" json:"status"`
	Grade        string     `gorm:"type:varchar(50)" json:"grade,omitempty"`
	SafetyStock  float64    `gorm:"type:decimal(15,3);default:0" json:"safetyStock"`
	OrganicType  string     `gorm:"type:varchar(50);default:'Natural'" json:"organicType,omitempty"`
	// Density: kg per liter (VCO 0.9), untuk konversi Liter <-> Kg. 0 = tidak diatur.
	Density float64 `gorm:"type:decimal(8,4);default:0" json:"density,omitempty"`
	// PurchaseUnit/PurchaseUnitSize: satuan beli standar (mis. Jerigen) dan isinya dalam satuan dasar (mis. 20 Kg).
	PurchaseUnit     string  `gorm:"type:varchar(20)" json:"purchaseUnit,omitempty"`
	PurchaseUnitSize float64 `gorm:"type:decimal(15,3);default:0" json:"purchaseUnitSize,omitempty"`
	// Certifications holds comma-separated certification codes or names (e.g. "EU, USDA, Halal, Kosher")
	Certifications string `gorm:"type:text" json:"certifications,omitempty"`
	// Packaging specific dimensions and specifications (Box: PxLxT, 1/2 gelombang; Sak: 2/3 layer)
	DimensionLength float64 `gorm:"type:decimal(10,2);default:0" json:"dimensionLength,omitempty"`
	DimensionWidth  float64 `gorm:"type:decimal(10,2);default:0" json:"dimensionWidth,omitempty"`
	DimensionHeight float64 `gorm:"type:decimal(10,2);default:0" json:"dimensionHeight,omitempty"`
	PackagingType   string  `gorm:"type:varchar(50)" json:"packagingType,omitempty"`
	PackagingSpec   string  `gorm:"type:varchar(100)" json:"packagingSpec,omitempty"`
	HSCode          string  `gorm:"type:varchar(50)" json:"hsCode,omitempty"`
	CountryOfOrigin string  `gorm:"type:varchar(100)" json:"countryOfOrigin,omitempty"`
	Remarks         string  `gorm:"type:text" json:"remarks,omitempty"`
	// VariantOf points a variant (e.g. "Merah / L") at its base product; nil for
	// ordinary products. Variants are one level deep and are sold, priced and
	// stocked as products in their own right.
	VariantOf    *uuid.UUID `gorm:"type:uuid;index" json:"variantOf,omitempty"`
	VariantLabel string     `gorm:"type:varchar(100)" json:"variantLabel,omitempty"`
	// MarketplacePlatform/MarketplaceProductID identify the marketplace
	// listing this product was synced from (e.g. tiktok_shop + TikTok's own
	// product id), set by the marketplace module's product sync.
	MarketplacePlatform  string `gorm:"type:varchar(30);index" json:"marketplacePlatform,omitempty"`
	MarketplaceProductID string `gorm:"type:varchar(150);index" json:"marketplaceProductId,omitempty"`
}

func (Product) TableName() string {
	return "products"
}

// ProductCategory and UnitOfMeasure are simple named master-data lists.
// Product.Category/Unit stay free-text (no FK) to avoid a breaking schema
// change - these give admins a canonical list to pick from in the UI.
type ProductCategory struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Name      string     `gorm:"type:varchar(100);not null;index" json:"name"`
	// Code is the short code (e.g. "GS") that starts every product code of the category.
	Code string `gorm:"type:varchar(10)" json:"code,omitempty"`
	// ParentID nests the category under another one (at most MaxCategoryDepth levels).
	ParentID *uuid.UUID `gorm:"type:uuid;index" json:"parentId,omitempty"`
}

func (ProductCategory) TableName() string {
	return "product_categories"
}

type UnitOfMeasure struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Name      string     `gorm:"type:varchar(50);not null;index" json:"name"`
	Symbol    string     `gorm:"type:varchar(10)" json:"symbol"`
}

func (UnitOfMeasure) TableName() string {
	return "units_of_measure"
}

// Certification represents standard certification masters (EU, USDA, COR, SNI, Fairtrade, Halal, Kosher, etc.)
type Certification struct {
	types.BaseEntity
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code           string     `gorm:"type:varchar(50);not null;index" json:"code"`
	Name           string     `gorm:"type:varchar(150);not null" json:"name"`
	Description    string     `gorm:"type:text" json:"description,omitempty"`
	Attachment     string     `gorm:"type:text" json:"attachment,omitempty"`
	AttachmentName string     `gorm:"type:varchar(255)" json:"attachmentName,omitempty"`
	IsActive       bool       `gorm:"not null;default:true" json:"isActive"`
	ValidFrom      string     `gorm:"type:varchar(20)" json:"validFrom,omitempty"`
	ValidUntil     string     `gorm:"type:varchar(20)" json:"validUntil,omitempty"`
}

func (Certification) TableName() string {
	return "product_certifications"
}

type ProductRepository interface {
	Create(ctx context.Context, product *Product) error
	// CreateWithGeneratedSKU assigns product.SKU = NextSKU(prefix, ...) and saves it
	// atomically, so two concurrent creates never receive the same running number.
	CreateWithGeneratedSKU(ctx context.Context, product *Product, prefix string) error
	GetByID(ctx context.Context, id uuid.UUID) (*Product, error)
	GetBySKU(ctx context.Context, sku string) (*Product, error)
	List(ctx context.Context, query types.PaginationQuery) ([]Product, int64, error)
	Update(ctx context.Context, product *Product) error
	Delete(ctx context.Context, id uuid.UUID) error
	Count(ctx context.Context) (int64, error)
	// CountVariants counts the variants of a base product.
	CountVariants(ctx context.Context, baseID uuid.UUID) (int64, error)
	// HasReferences reports whether the product is still referenced by any
	// stock level, stock movement, stock transfer, stock opname line, or BOM
	// record, so Delete can be blocked the same way warehouse delete is
	// blocked when stock level rows still reference the warehouse.
	HasReferences(ctx context.Context, id uuid.UUID) (bool, error)

	CreateCategory(ctx context.Context, c *ProductCategory) error
	GetCategoryByID(ctx context.Context, id uuid.UUID) (*ProductCategory, error)
	ListCategories(ctx context.Context) ([]ProductCategory, error)
	UpdateCategory(ctx context.Context, c *ProductCategory) error
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	UpdateProductCategoryName(ctx context.Context, oldName, newName string) error

	CreateUnit(ctx context.Context, u *UnitOfMeasure) error
	GetUnitByID(ctx context.Context, id uuid.UUID) (*UnitOfMeasure, error)
	ListUnits(ctx context.Context) ([]UnitOfMeasure, error)
	UpdateUnit(ctx context.Context, u *UnitOfMeasure) error
	DeleteUnit(ctx context.Context, id uuid.UUID) error

	CreateCertification(ctx context.Context, c *Certification) error
	GetCertificationByID(ctx context.Context, id uuid.UUID) (*Certification, error)
	GetCertificationByCode(ctx context.Context, code string) (*Certification, error)
	ListCertifications(ctx context.Context) ([]Certification, error)
	UpdateCertification(ctx context.Context, c *Certification) error
	DeleteCertification(ctx context.Context, id uuid.UUID) error
}
