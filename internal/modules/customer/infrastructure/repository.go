package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type customerRepository struct {
	db *gorm.DB
}

func NewCustomerRepository(db *gorm.DB) domain.CustomerRepository {
	return &customerRepository{db: db}
}

func (r *customerRepository) Create(ctx context.Context, customer *domain.Customer) error {
	tenantctx.SetTenantID(ctx, &customer.TenantID)
	return r.db.WithContext(ctx).Create(customer).Error
}

func (r *customerRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).Preload("ShippingAddresses").Where("id = ?", id).First(&customer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if err := r.hydrateCountryCurrency(ctx, []*domain.Customer{&customer}); err != nil {
		return nil, err
	}
	return &customer, nil
}

func (r *customerRepository) GetByCode(ctx context.Context, code string) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).Preload("ShippingAddresses").Where("code = ?", code).First(&customer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if err := r.hydrateCountryCurrency(ctx, []*domain.Customer{&customer}); err != nil {
		return nil, err
	}
	return &customer, nil
}

func (r *customerRepository) GetByName(ctx context.Context, name string) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).Where("LOWER(name) = LOWER(?)", strings.TrimSpace(name)).First(&customer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if err := r.hydrateCountryCurrency(ctx, []*domain.Customer{&customer}); err != nil {
		return nil, err
	}
	return &customer, nil
}

func (r *customerRepository) List(ctx context.Context, query types.PaginationQuery) ([]domain.Customer, int64, error) {
	var customers []domain.Customer
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Customer{}))

	if query.Search != "" {
		searchPattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("name ILIKE ? OR code ILIKE ? OR email ILIKE ? OR npwp ILIKE ? OR nik ILIKE ?", searchPattern, searchPattern, searchPattern, searchPattern, searchPattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	sortField := "created_at"
	sortDir := "desc"
	if query.SortBy != "" {
		sortField = query.SortBy
	}
	if query.SortDir != "" {
		sortDir = query.SortDir
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order(fmt.Sprintf("%s %s", sortField, sortDir)).
		Offset(offset).
		Limit(query.PerPage).
		Preload("ShippingAddresses").
		Find(&customers).Error
	if err != nil {
		return customers, total, err
	}
	ptrs := make([]*domain.Customer, len(customers))
	for i := range customers {
		ptrs[i] = &customers[i]
	}
	if err := r.hydrateCountryCurrency(ctx, ptrs); err != nil {
		return nil, 0, err
	}

	return customers, total, nil
}

func (r *customerRepository) hydrateCountryCurrency(ctx context.Context, list []*domain.Customer) error {
	seen := make(map[uuid.UUID]struct{})
	ids := make([]uuid.UUID, 0)
	for _, c := range list {
		if c != nil && c.CountryID != nil && *c.CountryID != uuid.Nil && strings.TrimSpace(c.CurrencyCode) == "" {
			if _, ok := seen[*c.CountryID]; !ok {
				seen[*c.CountryID] = struct{}{}
				ids = append(ids, *c.CountryID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	type countryCurrRow struct {
		ID           uuid.UUID
		CurrencyID   *uuid.UUID
		CurrencyCode string
	}
	var rows []countryCurrRow
	err := r.db.WithContext(ctx).Table("customer_countries").
		Select("id, currency_id, currency_code").
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			return nil
		}
		return err
	}
	byID := make(map[uuid.UUID]countryCurrRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, c := range list {
		if c == nil || c.CountryID == nil || strings.TrimSpace(c.CurrencyCode) != "" {
			continue
		}
		if row, ok := byID[*c.CountryID]; ok && strings.TrimSpace(row.CurrencyCode) != "" {
			c.CurrencyID = row.CurrencyID
			c.CurrencyCode = row.CurrencyCode
		}
	}
	return nil
}

func (r *customerRepository) Update(ctx context.Context, customer *domain.Customer) error {
	return r.db.WithContext(ctx).Omit("ShippingAddresses").Save(customer).Error
}

func (r *customerRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("customer_id = ?", id).Delete(&domain.CustomerAddress{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.Customer{}, id).Error
	})
}

func (r *customerRepository) Count(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.Customer{}).Count(&total).Error
	return total, err
}

// HasReferences checks, by customer_name, whether any Sales Order, Invoice,
// Quotation, or CRM Deal still references this customer. Raw table queries
// are used (rather than importing the sales/crm domain packages) to avoid a
// cross-module dependency cycle risk - these table/column names are stable,
// GORM-derived (see each entity's TableName()).
func (r *customerRepository) HasReferences(ctx context.Context, name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	db := r.db.WithContext(ctx)
	checks := []struct {
		table  string
		column string
	}{
		{"sales_orders", "customer_name"},
		{"sales_invoices", "customer_name"},
		{"sales_deliveries", "customer_name"},
		{"sales_returns", "customer_name"},
		{"sales_down_payments", "customer_name"},
		{"quotations", "customer_name"},
		{"crm_deals", "customer"},
	}
	for _, c := range checks {
		var count int64
		if err := db.Table(c.table).Where(c.column+" = ?", name).Count(&count).Error; err != nil {
			// Tolerate a missing table (e.g. tenant schema not yet migrated
			// with that module) rather than failing the whole check.
			if strings.Contains(err.Error(), "does not exist") {
				continue
			}
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (r *customerRepository) CodesWithPrefix(ctx context.Context, prefix string) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).Model(&domain.Customer{}).
		Where("code LIKE ?", prefix+"%").Pluck("code", &codes).Error
	return codes, err
}

func (r *customerRepository) ReplaceShippingAddresses(ctx context.Context, customerID uuid.UUID, addrs []domain.CustomerAddress) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("customer_id = ?", customerID).Delete(&domain.CustomerAddress{}).Error; err != nil {
			return err
		}
		if len(addrs) == 0 {
			return nil
		}
		for i := range addrs {
			addrs[i].ID = uuid.Nil
			addrs[i].CustomerID = customerID
		}
		return tx.Create(&addrs).Error
	})
}
