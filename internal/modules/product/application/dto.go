package application

import (
	"strings"
	"sort"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/google/uuid"
)

type CreateProductDTO struct {
	Barcode string `json:"barcode"`
	// SKU is ignored: the product code is generated as
	// <Kategori>-<Kategori 2>-<yyyymmdd>-<5 digit>, e.g. GS-SJ-20261221-00001.
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Category string `json:"category"`
	// SubCategory is Kategori 2, required when Category has sub categories.
	SubCategory string `json:"subCategory"`
	// ProductType is "barang" (default) or "jasa".
	ProductType string `json:"productType"`
	Unit             string  `json:"unit"`
	Stock            int     `json:"stock"`
	CostPrice        float64 `json:"costPrice"`
	SellingPrice     float64 `json:"sellingPrice"`
	Currency         string  `json:"currency,omitempty"`
	Status           string  `json:"status"`
	Grade            string  `json:"grade,omitempty"`
	SafetyStock      float64 `json:"safetyStock"`
	Density          float64 `json:"density,omitempty"`
	PurchaseUnit     string  `json:"purchaseUnit,omitempty"`
	PurchaseUnitSize float64 `json:"purchaseUnitSize,omitempty"`
	OrganicType      string  `json:"organicType,omitempty"`
	Certifications   string  `json:"certifications,omitempty"`
	DimensionLength  float64 `json:"dimensionLength,omitempty"`
	DimensionWidth   float64 `json:"dimensionWidth,omitempty"`
	DimensionHeight  float64 `json:"dimensionHeight,omitempty"`
	PackagingType    string  `json:"packagingType,omitempty"`
	PackagingSpec    string  `json:"packagingSpec,omitempty"`
	HSCode           string  `json:"hsCode,omitempty"`
	CountryOfOrigin  string  `json:"countryOfOrigin,omitempty"`
	Remarks          string  `json:"remarks,omitempty"`
	// VariantOf/VariantLabel make this product a variant of another.
	VariantOf    *uuid.UUID `json:"variantOf,omitempty"`
	VariantLabel string     `json:"variantLabel,omitempty"`
}

type UpdateProductDTO struct {
	// SKU is ignored: the product code never changes once generated.
	SKU              *string  `json:"sku,omitempty"`
	Barcode          *string  `json:"barcode,omitempty"`
	Name             *string  `json:"name,omitempty"`
	Category         *string  `json:"category,omitempty"`
	SubCategory      *string  `json:"subCategory,omitempty"`
	ProductType      *string  `json:"productType,omitempty"`
	Unit             *string  `json:"unit,omitempty"`
	Stock            *int     `json:"stock,omitempty"`
	CostPrice        *float64 `json:"costPrice,omitempty"`
	SellingPrice     *float64 `json:"sellingPrice,omitempty"`
	Currency         *string  `json:"currency,omitempty"`
	Status           *string  `json:"status,omitempty"`
	Grade            *string  `json:"grade,omitempty"`
	SafetyStock      *float64 `json:"safetyStock,omitempty"`
	Density          *float64 `json:"density,omitempty"`
	PurchaseUnit     *string  `json:"purchaseUnit,omitempty"`
	PurchaseUnitSize *float64 `json:"purchaseUnitSize,omitempty"`
	OrganicType      *string  `json:"organicType,omitempty"`
	Certifications   *string  `json:"certifications,omitempty"`
	DimensionLength  *float64 `json:"dimensionLength,omitempty"`
	DimensionWidth   *float64 `json:"dimensionWidth,omitempty"`
	DimensionHeight  *float64 `json:"dimensionHeight,omitempty"`
	PackagingType    *string  `json:"packagingType,omitempty"`
	PackagingSpec    *string  `json:"packagingSpec,omitempty"`
	HSCode           *string  `json:"hsCode,omitempty"`
	CountryOfOrigin  *string  `json:"countryOfOrigin,omitempty"`
	Remarks          *string  `json:"remarks,omitempty"`
	// VariantOf: send the base product id to make this a variant; send the nil
	// uuid (all zeros) to turn a variant back into an ordinary product.
	VariantOf    *uuid.UUID `json:"variantOf,omitempty"`
	VariantLabel *string    `json:"variantLabel,omitempty"`
}

type ProductResponseDTO struct {
	Barcode              string     `json:"barcode"`
	ID                   uuid.UUID  `json:"id"`
	SKU                  string     `json:"sku"`
	Name                 string     `json:"name"`
	Category             string     `json:"category"`
	SubCategory          string     `json:"subCategory,omitempty"`
	ProductType          string     `json:"productType"`
	ItemType             string     `json:"itemType,omitempty"`
	ItemTypeLabel        string     `json:"itemTypeLabel,omitempty"`
	Unit                 string     `json:"unit"`
	Stock                int        `json:"stock"`
	CostPrice            float64    `json:"costPrice"`
	SellingPrice         float64    `json:"sellingPrice"`
	Currency             string     `json:"currency,omitempty"`
	Status               string     `json:"status"`
	Grade                string     `json:"grade,omitempty"`
	SafetyStock          float64    `json:"safetyStock"`
	Density              float64    `json:"density,omitempty"`
	PurchaseUnit         string     `json:"purchaseUnit,omitempty"`
	PurchaseUnitSize     float64    `json:"purchaseUnitSize,omitempty"`
	OrganicType          string     `json:"organicType,omitempty"`
	Certifications       string     `json:"certifications,omitempty"`
	DimensionLength      float64    `json:"dimensionLength,omitempty"`
	DimensionWidth       float64    `json:"dimensionWidth,omitempty"`
	DimensionHeight      float64    `json:"dimensionHeight,omitempty"`
	PackagingType        string     `json:"packagingType,omitempty"`
	PackagingSpec        string     `json:"packagingSpec,omitempty"`
	HSCode               string     `json:"hsCode,omitempty"`
	CountryOfOrigin      string     `json:"countryOfOrigin,omitempty"`
	Remarks              string     `json:"remarks,omitempty"`
	IsBelowSafetyStock   bool       `json:"isBelowSafetyStock"`
	VariantOf            *uuid.UUID `json:"variantOf,omitempty"`
	VariantLabel         string     `json:"variantLabel,omitempty"`
	MarketplacePlatform  string     `json:"marketplacePlatform,omitempty"`
	MarketplaceProductID string     `json:"marketplaceProductId,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`
}

func ToProductResponse(p *domain.Product) *ProductResponseDTO {
	if p == nil {
		return nil
	}
	return &ProductResponseDTO{
		ID:                   p.ID,
		SKU:                  p.SKU,
		Barcode:              p.Barcode,
		Name:                 p.Name,
		Category:             p.Category,
		SubCategory:          p.SubCategory,
		ProductType:          productType(p.ProductType),
		ItemType:             p.ItemType,
		ItemTypeLabel:        domain.ItemTypeLabel(p.ItemType),
		Unit:                 p.Unit,
		Stock:                p.Stock,
		CostPrice:            p.CostPrice,
		SellingPrice:         p.SellingPrice,
		Currency:             p.Currency,
		Status:               p.Status,
		Grade:                p.Grade,
		SafetyStock:          p.SafetyStock,
		Density:              p.Density,
		PurchaseUnit:         p.PurchaseUnit,
		PurchaseUnitSize:     p.PurchaseUnitSize,
		OrganicType:          p.OrganicType,
		Certifications:       p.Certifications,
		DimensionLength:      p.DimensionLength,
		DimensionWidth:       p.DimensionWidth,
		DimensionHeight:      p.DimensionHeight,
		PackagingType:        p.PackagingType,
		PackagingSpec:        p.PackagingSpec,
		HSCode:               p.HSCode,
		CountryOfOrigin:      p.CountryOfOrigin,
		Remarks:              p.Remarks,
		IsBelowSafetyStock:   p.SafetyStock > 0 && float64(p.Stock) < p.SafetyStock,
		VariantOf:            p.VariantOf,
		VariantLabel:         p.VariantLabel,
		MarketplacePlatform:  p.MarketplacePlatform,
		MarketplaceProductID: p.MarketplaceProductID,
		CreatedAt:            p.CreatedAt,
		UpdatedAt:            p.UpdatedAt,
	}
}

func ToProductResponseList(products []domain.Product) []ProductResponseDTO {
	result := make([]ProductResponseDTO, len(products))
	for i, p := range products {
		result[i] = *ToProductResponse(&p)
	}
	return result
}

type CreateCategoryDTO struct {
	Name string `json:"name"`
	// Code is the 1-5 letter/digit code that starts product codes (e.g. "GS");
	// derived from the name when empty.
	Code string `json:"code,omitempty"`
	// ParentID nests the category under another one; empty for a top level category.
	ParentID string `json:"parentId,omitempty"`
}

type UpdateCategoryDTO struct {
	Name string `json:"name"`
	// Code: empty keeps the current code.
	Code string `json:"code,omitempty"`
	// ParentID: omitted keeps the current parent, "" moves it to the top level.
	ParentID *string `json:"parentId,omitempty"`
}

type CategoryResponseDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Code is the effective code (derived from the name for categories created before codes existed).
	Code     string     `json:"code"`
	ParentID *uuid.UUID `json:"parentId,omitempty"`
	// Level is 1 for a top level category; Path is "Gula > Gula Semut".
	Level int    `json:"level"`
	Path  string `json:"path"`
}

func categoryResponse(c domain.ProductCategory) CategoryResponseDTO {
	code := c.Code
	if code == "" {
		code = domain.DeriveCategoryCode(c.Name)
	}
	return CategoryResponseDTO{ID: c.ID, Name: c.Name, Code: code, ParentID: c.ParentID, Level: 1, Path: c.Name}
}

// ToCategoryResponseList orders the categories as a tree (parents before children).
func ToCategoryResponseList(items []domain.ProductCategory) []CategoryResponseDTO {
	result := make([]CategoryResponseDTO, len(items))
	for i, c := range items {
		result[i] = categoryResponse(c)
		lineage := domain.CategoryLineage(items, c.ID)
		if len(lineage) == 0 {
			continue
		}
		names := make([]string, len(lineage))
		for k, a := range lineage {
			names[k] = a.Name
		}
		result[i].Level = len(lineage)
		result[i].Path = strings.Join(names, " > ")
	}
	sort.SliceStable(result, func(a, b int) bool {
		return strings.ToLower(result[a].Path) < strings.ToLower(result[b].Path)
	})
	return result
}

type CreateUnitDTO struct {
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

type UpdateUnitDTO struct {
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

type UnitResponseDTO struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Symbol string    `json:"symbol"`
}

func ToUnitResponseList(items []domain.UnitOfMeasure) []UnitResponseDTO {
	result := make([]UnitResponseDTO, len(items))
	for i, u := range items {
		result[i] = UnitResponseDTO{ID: u.ID, Name: u.Name, Symbol: u.Symbol}
	}
	return result
}

type CreateCertificationDTO struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Attachment     string `json:"attachment,omitempty"`
	AttachmentName string `json:"attachmentName,omitempty"`
	IsActive       *bool  `json:"isActive,omitempty"`
	ValidFrom      string `json:"validFrom,omitempty"`
	ValidUntil     string `json:"validUntil,omitempty"`
}

type UpdateCertificationDTO struct {
	Code           *string `json:"code,omitempty"`
	Name           *string `json:"name,omitempty"`
	Description    *string `json:"description,omitempty"`
	Attachment     *string `json:"attachment,omitempty"`
	AttachmentName *string `json:"attachmentName,omitempty"`
	IsActive       *bool   `json:"isActive,omitempty"`
	ValidFrom      *string `json:"validFrom,omitempty"`
	ValidUntil     *string `json:"validUntil,omitempty"`
}

// CertificationExpiringSoonMonths: a valid certification is flagged
// "expiring_soon" this many calendar months before ValidUntil.
const CertificationExpiringSoonMonths = 1

type CertificationResponseDTO struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Description     string    `json:"description,omitempty"`
	Attachment      string    `json:"attachment,omitempty"`
	AttachmentName  string    `json:"attachmentName,omitempty"`
	IsActive        bool      `json:"isActive"`
	ValidFrom       string    `json:"validFrom,omitempty"`
	ValidUntil      string    `json:"validUntil,omitempty"`
	EffectiveStatus string    `json:"effectiveStatus"`
	// DaysLeft is days until ValidUntil (negative once expired); nil when open-ended.
	DaysLeft *int `json:"daysLeft,omitempty"`
}

func ComputeCertificationEffectiveStatus(isActive bool, validFrom, validUntil string, now time.Time) string {
	if !isActive {
		return "inactive"
	}
	today := now.Format("2006-01-02")
	if validUntil != "" && validUntil < today {
		return "expired"
	}
	if validFrom != "" && validFrom > today {
		return "not_yet_valid"
	}
	if validUntil != "" {
		soonThreshold := now.AddDate(0, CertificationExpiringSoonMonths, 0).Format("2006-01-02")
		if validUntil <= soonThreshold {
			return "expiring_soon"
		}
	}
	return "active"
}

func ToCertificationResponse(c *domain.Certification) CertificationResponseDTO {
	if c == nil {
		return CertificationResponseDTO{}
	}
	now := time.Now()
	resp := CertificationResponseDTO{
		ID:              c.ID,
		Code:            c.Code,
		Name:            c.Name,
		Description:     c.Description,
		Attachment:      c.Attachment,
		AttachmentName:  c.AttachmentName,
		IsActive:        c.IsActive,
		ValidFrom:       c.ValidFrom,
		ValidUntil:      c.ValidUntil,
		EffectiveStatus: ComputeCertificationEffectiveStatus(c.IsActive, c.ValidFrom, c.ValidUntil, now),
	}
	if c.ValidUntil != "" {
		if end, err := time.ParseInLocation("2006-01-02", c.ValidUntil, now.Location()); err == nil {
			today, _ := time.ParseInLocation("2006-01-02", now.Format("2006-01-02"), now.Location())
			days := int(end.Sub(today).Hours() / 24)
			resp.DaysLeft = &days
		}
	}
	return resp
}

func ToCertificationResponseList(items []domain.Certification) []CertificationResponseDTO {
	result := make([]CertificationResponseDTO, len(items))
	for i := range items {
		result[i] = ToCertificationResponse(&items[i])
	}
	return result
}

// productType reads a blank value (products built outside this module) as goods.
func productType(v string) string {
	if v == "" {
		return "barang"
	}
	return v
}
