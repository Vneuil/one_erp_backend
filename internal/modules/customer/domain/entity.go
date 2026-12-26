package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type Customer struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this customer to one business unit within the company
	// (see modules/workspace). Nil means it belongs to no specific tenant.
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code     string     `gorm:"type:varchar(50);not null;index" json:"code"`
	Name     string     `gorm:"type:varchar(255);not null" json:"name"`
	Email    string     `gorm:"type:varchar(255)" json:"email"`
	Phone    string     `gorm:"type:varchar(50)" json:"phone"`
	Address  string     `gorm:"type:text" json:"address"`
	// NPWP (15/16 digits) and NIK (16 digits) identify the buyer on Faktur Pajak.
	NPWP    string `gorm:"type:varchar(20)" json:"npwp"`
	NIK     string `gorm:"type:varchar(20)" json:"nik"`
	Segment string `gorm:"type:varchar(100);default:'Enterprise B2B'" json:"segment"`
	Status  string `gorm:"type:varchar(50);default:'Active'" json:"status"`

	// CustomerType is B2B (company) or B2C (individual); the code is built from it:
	// B2B-0001 / B2C-0001.
	CustomerType string `gorm:"type:varchar(10);index" json:"customerType,omitempty"`
	// CustomerTypeID and CustomerTypeName link to master data customer_types (TOP module)
	CustomerTypeID   *uuid.UUID `gorm:"type:uuid;index" json:"customerTypeId,omitempty"`
	CustomerTypeName string     `gorm:"type:varchar(100)" json:"customerTypeName,omitempty"`
	// PaymentTermID and PaymentTermName link to master data payment_terms (TOP module)
	PaymentTermID   *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTermName string     `gorm:"type:varchar(100)" json:"paymentTermName,omitempty"`
	// Contact person block - required for B2B customers.
	ContactPerson string `gorm:"type:varchar(150)" json:"contactPerson,omitempty"`
	ContactPhone  string `gorm:"type:varchar(50)" json:"contactPhone,omitempty"`
	ContactMobile string `gorm:"type:varchar(50)" json:"contactMobile,omitempty"`
	ContactWA     string `gorm:"type:varchar(50)" json:"contactWhatsapp,omitempty"`
	// Office (billing) address parts; Address keeps the street line.
	City string `gorm:"type:varchar(100);default:'Semarang'" json:"city"`
	// CountryID/CountryName link to the Country master (kelola via popup di Master Pelanggan).
	CountryID   *uuid.UUID `gorm:"type:uuid;index" json:"countryId,omitempty"`
	CountryName string     `gorm:"type:varchar(100)" json:"countryName,omitempty"`
	// CurrencyID/CurrencyCode default from Country and can be overridden per customer.
	CurrencyID   *uuid.UUID `gorm:"type:uuid;index" json:"currencyId,omitempty"`
	CurrencyCode string     `gorm:"type:varchar(10);index" json:"currencyCode,omitempty"`
	// SaleType marks whether this customer defaults to "local" or "export" sales (S3-08).
	SaleType string `gorm:"type:varchar(16);default:'local';index" json:"saleType,omitempty"`
	// CityID links to the City master (many cities per country); City keeps the name.
	CityID     *uuid.UUID `gorm:"type:uuid;index" json:"cityId,omitempty"`
	Province   string     `gorm:"type:varchar(100)" json:"province,omitempty"`
	PostalCode string     `gorm:"type:varchar(10)" json:"postalCode,omitempty"`
	// ShippingAddresses are delivery addresses that may differ from the office
	// address (warehouse / production site). Sales Orders pick from this list.
	ShippingAddresses []CustomerAddress `gorm:"foreignKey:CustomerID" json:"shippingAddresses,omitempty"`
}

// CustomerAddress is one delivery address of a customer.
type CustomerAddress struct {
	types.BaseEntity
	CustomerID uuid.UUID `gorm:"type:uuid;not null;index" json:"customerId"`
	Label      string    `gorm:"type:varchar(100)" json:"label"` // e.g. "Gudang", "Pabrik"
	// ShipToParty is the company/party receiving the goods, when it is not the
	// customer itself (e.g. a forwarder or the buyer's factory).
	ShipToParty   string `gorm:"type:varchar(255)" json:"shipToParty,omitempty"`
	RecipientName string `gorm:"type:varchar(150)" json:"recipientName,omitempty"`
	Phone         string `gorm:"type:varchar(50)" json:"phone,omitempty"`
	Address       string `gorm:"type:text;not null" json:"address"`
	City          string `gorm:"type:varchar(100)" json:"city,omitempty"`
	Province      string `gorm:"type:varchar(100)" json:"province,omitempty"`
	PostalCode    string `gorm:"type:varchar(10)" json:"postalCode,omitempty"`
	// CountryID/CountryName link to the Country master; required on save.
	CountryID   *uuid.UUID `gorm:"type:uuid;index" json:"countryId,omitempty"`
	CountryName string     `gorm:"type:varchar(100)" json:"countryName,omitempty"`
	IsDefault   bool       `gorm:"default:false" json:"isDefault"`
}

func (CustomerAddress) TableName() string { return "customer_addresses" }

func (Customer) TableName() string {
	return "customers"
}

type CustomerRepository interface {
	Create(ctx context.Context, customer *Customer) error
	GetByID(ctx context.Context, id uuid.UUID) (*Customer, error)
	GetByCode(ctx context.Context, code string) (*Customer, error)
	GetByName(ctx context.Context, name string) (*Customer, error)
	List(ctx context.Context, query types.PaginationQuery) ([]Customer, int64, error)
	Update(ctx context.Context, customer *Customer) error
	Delete(ctx context.Context, id uuid.UUID) error
	Count(ctx context.Context) (int64, error)
	// CodesWithPrefix returns existing codes starting with prefix (B2B-/B2C-).
	CodesWithPrefix(ctx context.Context, prefix string) ([]string, error)
	// ReplaceShippingAddresses swaps the customer's delivery addresses wholesale.
	ReplaceShippingAddresses(ctx context.Context, customerID uuid.UUID, addrs []CustomerAddress) error
	// HasReferences reports whether this customer (matched by name, since
	// Sales Orders/Invoices/Quotations/Deals only carry a customerName
	// string, not a customer ID FK) is still referenced by any Sales Order,
	// Invoice, Quotation, or CRM Deal, so Delete can be blocked the same way
	// warehouse/product delete is blocked when dependents still exist.
	HasReferences(ctx context.Context, name string) (bool, error)
}

// Country is a selectable country for customers (master list managed in the UI).
type Country struct {
	types.BaseEntity
	CompanyID    *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Name         string     `gorm:"type:varchar(100);not null;index" json:"name"`
	CurrencyID   *uuid.UUID `gorm:"type:uuid;index" json:"currencyId,omitempty"`
	CurrencyCode string     `gorm:"type:varchar(10);index" json:"currencyCode,omitempty"`
}

func (Country) TableName() string { return "customer_countries" }

// CurrencyRef is a lightweight projection of modules/currency's currencies table
// to avoid a cross-module import cycle.
type CurrencyRef struct {
	ID   uuid.UUID
	Code string
}

type CountryRepository interface {
	Create(ctx context.Context, c *Country) error
	GetByID(ctx context.Context, id uuid.UUID) (*Country, error)
	GetByName(ctx context.Context, name string) (*Country, error)
	List(ctx context.Context) ([]Country, error)
	Update(ctx context.Context, c *Country) error
	Delete(ctx context.Context, id uuid.UUID) error
	Count(ctx context.Context) (int64, error)
	// CitiesIn counts cities that belong to the country.
	CitiesIn(ctx context.Context, id uuid.UUID) (int64, error)
	// CustomersUsing counts customers that reference the country.
	CustomersUsing(ctx context.Context, id uuid.UUID) (int64, error)
	// RenameInCustomers keeps the denormalised customers.country_name in sync.
	RenameInCustomers(ctx context.Context, id uuid.UUID, name string) error
	// FindCurrencyByID/FindCurrencyByCode look up active currencies without importing modules/currency.
	FindCurrencyByID(ctx context.Context, id uuid.UUID) (*CurrencyRef, error)
	FindCurrencyByCode(ctx context.Context, code string) (*CurrencyRef, error)
	// SyncCurrencyInCustomers updates customers that inherited the country's previous currency
	// (or had no currency yet) while preserving explicit per-customer overrides.
	SyncCurrencyInCustomers(ctx context.Context, countryID uuid.UUID, prevCurrencyID *uuid.UUID, currencyID *uuid.UUID, currencyCode string) error
}

// City belongs to exactly one Country (one country, many cities).
type City struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	CountryID uuid.UUID  `gorm:"type:uuid;not null;index" json:"countryId"`
	Name      string     `gorm:"type:varchar(100);not null;index" json:"name"`
}

func (City) TableName() string { return "customer_cities" }

type CityRepository interface {
	Create(ctx context.Context, c *City) error
	GetByID(ctx context.Context, id uuid.UUID) (*City, error)
	GetByName(ctx context.Context, countryID uuid.UUID, name string) (*City, error)
	List(ctx context.Context, countryID *uuid.UUID) ([]City, error)
	Update(ctx context.Context, c *City) error
	Delete(ctx context.Context, id uuid.UUID) error
	CustomersUsing(ctx context.Context, id uuid.UUID) (int64, error)
	// RenameInCustomers keeps the denormalised customers.city in sync.
	RenameInCustomers(ctx context.Context, id uuid.UUID, name string) error
}
