package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/taxid"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type CustomerUseCase interface {
	Create(ctx context.Context, dto CreateCustomerDTO) (*CustomerResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*CustomerResponseDTO, error)
	List(ctx context.Context, query types.PaginationQuery) ([]CustomerResponseDTO, types.PaginationMeta, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateCustomerDTO) (*CustomerResponseDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
	SetStatus(ctx context.Context, id uuid.UUID, status string) (*CustomerResponseDTO, error)
	SeedInitialData(ctx context.Context) error
}

type CustomerOption func(*customerUseCase)

func WithCountryRepo(countries domain.CountryRepository) CustomerOption {
	return func(uc *customerUseCase) {
		uc.countries = countries
	}
}

type customerUseCase struct {
	repo      domain.CustomerRepository
	countries domain.CountryRepository
}

func NewCustomerUseCase(repo domain.CustomerRepository, opts ...CustomerOption) CustomerUseCase {
	uc := &customerUseCase{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(uc)
		}
	}
	return uc
}

func (uc *customerUseCase) resolveExplicitCurrency(ctx context.Context, currencyID *uuid.UUID, currencyCode string) (*uuid.UUID, string, error) {
	if currencyID != nil {
		if *currencyID == uuid.Nil {
			return nil, "", nil
		}
		if uc.countries != nil {
			ref, err := uc.countries.FindCurrencyByID(ctx, *currencyID)
			if err != nil {
				return nil, "", apperrors.NewInternal(err, "Failed to verify currency")
			}
			if ref == nil {
				return nil, "", apperrors.NewBadRequest("Currency not found")
			}
			id := ref.ID
			return &id, strings.ToUpper(strings.TrimSpace(ref.Code)), nil
		}
		id := *currencyID
		return &id, strings.ToUpper(strings.TrimSpace(currencyCode)), nil
	}
	if code := strings.ToUpper(strings.TrimSpace(currencyCode)); code != "" {
		if uc.countries != nil {
			ref, err := uc.countries.FindCurrencyByCode(ctx, code)
			if err != nil {
				return nil, "", apperrors.NewInternal(err, "Failed to verify currency")
			}
			if ref == nil {
				return nil, "", apperrors.NewBadRequest("Currency not found")
			}
			id := ref.ID
			return &id, strings.ToUpper(strings.TrimSpace(ref.Code)), nil
		}
		return nil, code, nil
	}
	return nil, "", nil
}

// prepareShippingAddresses requires a country on every delivery address and
// fills its name from the Country master. It runs before the customer is saved
// so a rejected address never leaves a half-saved record.
func (uc *customerUseCase) prepareShippingAddresses(ctx context.Context, addrs []AddressDTO) error {
	for i := range addrs {
		a := &addrs[i]
		if strings.TrimSpace(a.Address) == "" {
			continue
		}
		if a.CountryID != nil && *a.CountryID == uuid.Nil {
			a.CountryID = nil
		}
		if a.CountryID != nil && uc.countries != nil {
			country, err := uc.countries.GetByID(ctx, *a.CountryID)
			if err != nil {
				return apperrors.NewInternal(err, "Failed to get country")
			}
			if country == nil {
				return apperrors.NewBadRequest("Country not found")
			}
			a.CountryName = country.Name
		}
		if strings.TrimSpace(a.CountryName) == "" {
			return apperrors.NewBadRequest("Negara wajib diisi pada setiap alamat kirim")
		}
	}
	return nil
}

func (uc *customerUseCase) Create(ctx context.Context, dto CreateCustomerDTO) (*CustomerResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)

	if name == "" {
		return nil, apperrors.NewBadRequest("Customer Name is required")
	}
	ctype, err := normalizeCustomerType(dto.CustomerType)
	if err != nil {
		return nil, err
	}
	// The code (<TIPE>-<5 digit>) is always generated; a client-supplied dto.Code is ignored.
	code, err := uc.nextCode(ctx, ctype)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate customer code")
	}
	if err := validateB2BContact(ctype, dto.ContactPerson, dto.ContactPhone, dto.ContactMobile, dto.ContactWhatsapp); err != nil {
		return nil, err
	}

	status := dto.Status
	if status == "" {
		status = "Active"
	}
	segment := dto.Segment
	if segment == "" {
		segment = "Enterprise B2B"
		if ctype == CustomerTypeB2C {
			segment = "Retail Individual"
		}
	}

	npwp, err := taxid.NPWP(dto.NPWP)
	if err != nil {
		return nil, err
	}
	nik, err := taxid.NIK(dto.NIK)
	if err != nil {
		return nil, err
	}

	countryName := strings.TrimSpace(dto.CountryName)
	var currencyID *uuid.UUID
	var currencyCode string
	hasExplicitCurrency := (dto.CurrencyID != nil && *dto.CurrencyID != uuid.Nil) || strings.TrimSpace(dto.CurrencyCode) != ""
	if hasExplicitCurrency {
		currencyID, currencyCode, err = uc.resolveExplicitCurrency(ctx, dto.CurrencyID, dto.CurrencyCode)
		if err != nil {
			return nil, err
		}
	} else if dto.CountryID != nil && *dto.CountryID != uuid.Nil && uc.countries != nil {
		country, err := uc.countries.GetByID(ctx, *dto.CountryID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get country")
		}
		if country != nil {
			if countryName == "" {
				countryName = country.Name
			}
			currencyID = country.CurrencyID
			currencyCode = country.CurrencyCode
		}
	}

	saleType := strings.ToLower(strings.TrimSpace(dto.SaleType))
	if saleType != "export" && saleType != "local" {
		if currencyCode != "" && !strings.EqualFold(currencyCode, "IDR") {
			saleType = "export"
		} else {
			saleType = "local"
		}
	}

	if err := uc.prepareShippingAddresses(ctx, dto.ShippingAddresses); err != nil {
		return nil, err
	}

	customer := &domain.Customer{
		Code:             code,
		CustomerType:     ctype,
		CustomerTypeID:   dto.CustomerTypeID,
		CustomerTypeName: strings.TrimSpace(dto.CustomerTypeName),
		PaymentTermID:    dto.PaymentTermID,
		PaymentTermName:  strings.TrimSpace(dto.PaymentTermName),
		Name:             name,
		Email:         dto.Email,
		Phone:         dto.Phone,
		Address:       dto.Address,
		City:          cityOrDefault(dto.City, dto.CountryID),
		CityID:        dto.CityID,
		CountryID:     dto.CountryID,
		CountryName:   countryName,
		CurrencyID:    currencyID,
		CurrencyCode:  currencyCode,
		SaleType:      saleType,
		Province:      dto.Province,
		PostalCode:    dto.PostalCode,
		NPWP:          npwp,
		NIK:           nik,
		Segment:       segment,
		Status:        status,
		ContactPerson: strings.TrimSpace(dto.ContactPerson),
		ContactPhone:  strings.TrimSpace(dto.ContactPhone),
		ContactMobile: strings.TrimSpace(dto.ContactMobile),
		ContactWA:     strings.TrimSpace(dto.ContactWhatsapp),
	}

	if err := uc.repo.Create(ctx, customer); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create customer")
	}
	if len(dto.ShippingAddresses) > 0 {
		if err := uc.repo.ReplaceShippingAddresses(ctx, customer.ID, toAddressEntities(dto.ShippingAddresses)); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to save shipping addresses")
		}
		if reloaded, _ := uc.repo.GetByID(ctx, customer.ID); reloaded != nil {
			customer = reloaded
		}
	}

	return ToCustomerResponse(customer), nil
}

func (uc *customerUseCase) GetByID(ctx context.Context, id uuid.UUID) (*CustomerResponseDTO, error) {
	customer, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve customer")
	}
	if customer == nil {
		return nil, apperrors.NewNotFound("Customer not found")
	}
	return ToCustomerResponse(customer), nil
}

func (uc *customerUseCase) List(ctx context.Context, query types.PaginationQuery) ([]CustomerResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	customers, total, err := uc.repo.List(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list customers")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToCustomerResponseList(customers), meta, nil
}

func (uc *customerUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateCustomerDTO) (*CustomerResponseDTO, error) {
	customer, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get customer")
	}
	if customer == nil {
		return nil, apperrors.NewNotFound("Customer not found")
	}

	if dto.Name != nil {
		customer.Name = *dto.Name
	}
	// The customer code is system-generated and stays stable even if the type later
	// changes; dto.Code is ignored.
	if dto.CustomerType != nil {
		t, err := normalizeCustomerType(*dto.CustomerType)
		if err != nil {
			return nil, err
		}
		customer.CustomerType = t
	}
	if dto.CustomerTypeID != nil {
		customer.CustomerTypeID = dto.CustomerTypeID
	}
	if dto.CustomerTypeName != nil {
		customer.CustomerTypeName = strings.TrimSpace(*dto.CustomerTypeName)
	}
	if dto.PaymentTermID != nil {
		customer.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTermName != nil {
		customer.PaymentTermName = strings.TrimSpace(*dto.PaymentTermName)
	}
	if dto.City != nil {
		customer.City = strings.TrimSpace(*dto.City)
	}
	prevCountryID := customer.CountryID
	if dto.CountryID != nil {
		if *dto.CountryID == uuid.Nil {
			customer.CountryID = nil
		} else {
			customer.CountryID = dto.CountryID
		}
	}
	countryChanged := !sameUUIDPtr(prevCountryID, customer.CountryID)
	currencyProvided := dto.CurrencyID != nil || dto.CurrencyCode != nil
	if dto.CurrencyID != nil {
		if *dto.CurrencyID == uuid.Nil {
			customer.CurrencyID = nil
			customer.CurrencyCode = ""
		} else {
			codeArg := ""
			if dto.CurrencyCode != nil {
				codeArg = *dto.CurrencyCode
			}
			currID, currCode, err := uc.resolveExplicitCurrency(ctx, dto.CurrencyID, codeArg)
			if err != nil {
				return nil, err
			}
			customer.CurrencyID = currID
			customer.CurrencyCode = currCode
		}
	} else if dto.CurrencyCode != nil {
		code := strings.TrimSpace(*dto.CurrencyCode)
		if code == "" {
			customer.CurrencyID = nil
			customer.CurrencyCode = ""
		} else {
			currID, currCode, err := uc.resolveExplicitCurrency(ctx, nil, code)
			if err != nil {
				return nil, err
			}
			customer.CurrencyID = currID
			customer.CurrencyCode = currCode
		}
	}
	if countryChanged && !currencyProvided {
		if customer.CountryID == nil {
			customer.CurrencyID = nil
			customer.CurrencyCode = ""
		} else if uc.countries != nil {
			country, err := uc.countries.GetByID(ctx, *customer.CountryID)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get country")
			}
			if country != nil {
				customer.CurrencyID = country.CurrencyID
				customer.CurrencyCode = country.CurrencyCode
				if dto.CountryName == nil {
					customer.CountryName = country.Name
				}
			}
		}
	}
	if dto.CityID != nil {
		if *dto.CityID == uuid.Nil {
			customer.CityID = nil
		} else {
			customer.CityID = dto.CityID
		}
	}
	if dto.CountryName != nil {
		customer.CountryName = strings.TrimSpace(*dto.CountryName)
	}
	if dto.SaleType != nil {
		st := strings.ToLower(strings.TrimSpace(*dto.SaleType))
		if st == "export" || st == "local" {
			customer.SaleType = st
		}
	}
	if dto.Province != nil {
		customer.Province = *dto.Province
	}
	if dto.PostalCode != nil {
		customer.PostalCode = *dto.PostalCode
	}
	if dto.ContactPerson != nil {
		customer.ContactPerson = strings.TrimSpace(*dto.ContactPerson)
	}
	if dto.ContactPhone != nil {
		customer.ContactPhone = strings.TrimSpace(*dto.ContactPhone)
	}
	if dto.ContactMobile != nil {
		customer.ContactMobile = strings.TrimSpace(*dto.ContactMobile)
	}
	if dto.ContactWhatsapp != nil {
		customer.ContactWA = strings.TrimSpace(*dto.ContactWhatsapp)
	}
	if dto.Email != nil {
		customer.Email = *dto.Email
	}
	if dto.Phone != nil {
		customer.Phone = *dto.Phone
	}
	if dto.Address != nil {
		customer.Address = *dto.Address
	}
	if dto.NPWP != nil {
		npwp, err := taxid.NPWP(*dto.NPWP)
		if err != nil {
			return nil, err
		}
		customer.NPWP = npwp
	}
	if dto.NIK != nil {
		nik, err := taxid.NIK(*dto.NIK)
		if err != nil {
			return nil, err
		}
		customer.NIK = nik
	}
	if dto.Segment != nil {
		customer.Segment = *dto.Segment
	}
	if dto.Status != nil {
		status, err := normalizeStatus(*dto.Status)
		if err != nil {
			return nil, err
		}
		if status != customer.Status && !canChangeStatus(ctx) {
			return nil, apperrors.NewForbidden("Only Manager or Admin can change customer status")
		}
		customer.Status = status
	}

	customer.City = cityOrDefault(customer.City, customer.CountryID)

	// Only explicit B2B records are validated; legacy rows without a type stay editable.
	if err := validateB2BContact(customer.CustomerType, customer.ContactPerson, customer.ContactPhone, customer.ContactMobile, customer.ContactWA); err != nil {
		return nil, err
	}

	if dto.ShippingAddresses != nil {
		if err := uc.prepareShippingAddresses(ctx, *dto.ShippingAddresses); err != nil {
			return nil, err
		}
	}

	if err := uc.repo.Update(ctx, customer); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update customer")
	}
	if dto.ShippingAddresses != nil {
		if err := uc.repo.ReplaceShippingAddresses(ctx, customer.ID, toAddressEntities(*dto.ShippingAddresses)); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to save shipping addresses")
		}
		if reloaded, _ := uc.repo.GetByID(ctx, customer.ID); reloaded != nil {
			customer = reloaded
		}
	}

	return ToCustomerResponse(customer), nil
}

// Delete removes a customer, but only if it is not still referenced by any
// Sales Order, Invoice, Quotation, or CRM Deal, mirroring the "block delete
// if referenced" convention used for warehouses/products.
func (uc *customerUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	customer, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get customer")
	}
	if customer == nil {
		return apperrors.NewNotFound("Customer not found")
	}
	referenced, err := uc.repo.HasReferences(ctx, customer.Name)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check customer references")
	}
	if referenced {
		return apperrors.NewConflict("Cannot delete customer: it is referenced by existing sales orders, invoices, quotations, or deals")
	}
	return uc.repo.Delete(ctx, id)
}

func (uc *customerUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	initial := []CreateCustomerDTO{
		{
			Name:          "PT Graha Konstruksi Nusantara",
			Email:         "procurement@grahakonstruksi.co.id",
			Phone:         "+62 21 8901 2345",
			Address:       "Kawasan Industri MM2100 Blok C, Cikarang Barat",
			Segment:       "Enterprise B2B",
			Status:        "Active",
			ContactPerson: "Bagian Pengadaan", ContactPhone: "+62 21 8901 2345",
		},
		{
			Name:          "CV Surya Makmur Logistik",
			Email:         "order@suryamakmur.id",
			Phone:         "+62 31 5566 7788",
			Address:       "Jl. Rungkut Industri Raya No. 45, Surabaya",
			Segment:       "Wholesale & Distributor",
			Status:        "Active",
			ContactPerson: "Bagian Order", ContactPhone: "+62 31 5566 7788",
		},
		{
			Name:          "PT Sentosa Jaya Abadi",
			Email:         "finance@sentosajaya.com",
			Phone:         "+62 21 5544 3322",
			Address:       "Jl. Daan Mogot Km 12, Jakarta Barat",
			Segment:       "Retail Network",
			Status:        "Active",
			ContactPerson: "Bagian Keuangan", ContactPhone: "+62 21 5544 3322",
		},
	}

	for _, item := range initial {
		_, _ = uc.Create(ctx, item)
	}
	return nil
}

// SetStatus activates or deactivates a customer without touching its history.
func (uc *customerUseCase) SetStatus(ctx context.Context, id uuid.UUID, status string) (*CustomerResponseDTO, error) {
	normalized, err := normalizeStatus(status)
	if err != nil {
		return nil, err
	}
	customer, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get customer")
	}
	if customer == nil {
		return nil, apperrors.NewNotFound("Customer not found")
	}
	customer.Status = normalized
	if err := uc.repo.Update(ctx, customer); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update customer status")
	}
	return ToCustomerResponse(customer), nil
}

func canChangeStatus(ctx context.Context) bool {
	if actor.IsRBACActive(ctx) {
		return actor.CanEditModule(ctx, "customers")
	}
	roles := actor.RolesFrom(ctx)
	if len(roles) == 0 {
		return true
	}
	for _, r := range roles {
		if strings.EqualFold(r, "admin") || strings.EqualFold(r, "superadmin") || strings.EqualFold(r, "owner") || strings.EqualFold(r, "manager") {
			return true
		}
	}
	return false
}

// nextCode returns the next free "B2B-NNNN" / "B2C-NNNN" code.
func (uc *customerUseCase) nextCode(ctx context.Context, ctype string) (string, error) {
	existing, err := uc.repo.CodesWithPrefix(ctx, customerCodePrefix(ctype)+"-")
	if err != nil {
		return "", err
	}
	for seq := nextCustomerSeq(ctype, existing); seq < 10000000; seq++ {
		candidate := formatCustomerCode(ctype, seq)
		taken, err := uc.repo.GetByCode(ctx, candidate)
		if err != nil {
			return "", err
		}
		if taken == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no free customer code found")
}
