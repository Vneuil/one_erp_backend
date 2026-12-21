package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	"github.com/google/uuid"
)

type memCountryRepo struct {
	countries  map[uuid.UUID]*domain.Country
	currencies map[uuid.UUID]domain.CurrencyRef
	syncCalls  int
	lastSync   struct {
		countryID      uuid.UUID
		prevCurrencyID *uuid.UUID
		currencyID     *uuid.UUID
		currencyCode   string
	}
}

func newMemCountryRepo(refs ...domain.CurrencyRef) *memCountryRepo {
	r := &memCountryRepo{
		countries:  make(map[uuid.UUID]*domain.Country),
		currencies: make(map[uuid.UUID]domain.CurrencyRef),
	}
	for _, ref := range refs {
		r.currencies[ref.ID] = ref
	}
	return r
}

func (m *memCountryRepo) Create(_ context.Context, c *domain.Country) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	cp := *c
	m.countries[cp.ID] = &cp
	return nil
}

func (m *memCountryRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Country, error) {
	c, ok := m.countries[id]
	if !ok {
		return nil, nil
	}
	cp := *c
	return &cp, nil
}

func (m *memCountryRepo) GetByName(_ context.Context, name string) (*domain.Country, error) {
	for _, c := range m.countries {
		if strings.EqualFold(c.Name, strings.TrimSpace(name)) {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memCountryRepo) List(_ context.Context) ([]domain.Country, error) {
	out := make([]domain.Country, 0, len(m.countries))
	for _, c := range m.countries {
		out = append(out, *c)
	}
	return out, nil
}

func (m *memCountryRepo) Update(_ context.Context, c *domain.Country) error {
	cp := *c
	m.countries[cp.ID] = &cp
	return nil
}

func (m *memCountryRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(m.countries, id)
	return nil
}

func (m *memCountryRepo) Count(_ context.Context) (int64, error) {
	return int64(len(m.countries)), nil
}

func (m *memCountryRepo) CitiesIn(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *memCountryRepo) CustomersUsing(_ context.Context, _ uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *memCountryRepo) RenameInCustomers(_ context.Context, _ uuid.UUID, _ string) error {
	return nil
}

func (m *memCountryRepo) FindCurrencyByID(_ context.Context, id uuid.UUID) (*domain.CurrencyRef, error) {
	ref, ok := m.currencies[id]
	if !ok {
		return nil, nil
	}
	cp := ref
	return &cp, nil
}

func (m *memCountryRepo) FindCurrencyByCode(_ context.Context, code string) (*domain.CurrencyRef, error) {
	for _, ref := range m.currencies {
		if strings.EqualFold(ref.Code, strings.TrimSpace(code)) {
			cp := ref
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memCountryRepo) SyncCurrencyInCustomers(_ context.Context, countryID uuid.UUID, prevCurrencyID *uuid.UUID, currencyID *uuid.UUID, currencyCode string) error {
	m.syncCalls++
	m.lastSync.countryID = countryID
	m.lastSync.prevCurrencyID = prevCurrencyID
	m.lastSync.currencyID = currencyID
	m.lastSync.currencyCode = currencyCode
	return nil
}

func TestCountryCurrencyCRUDAndSync(t *testing.T) {
	ctx := context.Background()
	idr := domain.CurrencyRef{ID: uuid.New(), Code: "IDR"}
	usd := domain.CurrencyRef{ID: uuid.New(), Code: "USD"}
	repo := newMemCountryRepo(idr, usd)
	uc := NewCountryUseCase(repo)

	// Reject unknown currency on create.
	unknownID := uuid.New()
	if _, err := uc.Create(ctx, SaveCountryDTO{Name: "Unknownland", CurrencyID: &unknownID}); err == nil {
		t.Fatal("expected error when creating country with unknown currency ID")
	}

	// Create country with valid currency.
	created, err := uc.Create(ctx, SaveCountryDTO{Name: "Amerika Serikat", CurrencyID: &usd.ID})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.CurrencyCode != "USD" || created.CurrencyID == nil || *created.CurrencyID != usd.ID {
		t.Fatalf("got currency %v/%q, want %v/USD", created.CurrencyID, created.CurrencyCode, usd.ID)
	}

	// Updating only the name must preserve currency and not trigger sync.
	renamed, err := uc.Update(ctx, created.ID, SaveCountryDTO{Name: "United States"})
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if renamed.CurrencyCode != "USD" || renamed.CurrencyID == nil || *renamed.CurrencyID != usd.ID {
		t.Fatalf("rename wiped currency: got %v/%q", renamed.CurrencyID, renamed.CurrencyCode)
	}
	if repo.syncCalls != 0 {
		t.Fatalf("expected 0 sync calls on rename-only, got %d", repo.syncCalls)
	}

	// Changing currency must trigger SyncCurrencyInCustomers.
	updated, err := uc.Update(ctx, created.ID, SaveCountryDTO{Name: "United States", CurrencyID: &idr.ID})
	if err != nil {
		t.Fatalf("update currency failed: %v", err)
	}
	if updated.CurrencyCode != "IDR" {
		t.Fatalf("got currency code %q, want IDR", updated.CurrencyCode)
	}
	if repo.syncCalls != 1 || repo.lastSync.currencyCode != "IDR" || repo.lastSync.prevCurrencyID == nil || *repo.lastSync.prevCurrencyID != usd.ID {
		t.Fatalf("unexpected sync call: count=%d last=%+v", repo.syncCalls, repo.lastSync)
	}

	// Clearing currency with uuid.Nil clears it and syncs again.
	nilID := uuid.Nil
	cleared, err := uc.Update(ctx, created.ID, SaveCountryDTO{Name: "United States", CurrencyID: &nilID})
	if err != nil {
		t.Fatalf("clear currency failed: %v", err)
	}
	if cleared.CurrencyID != nil || cleared.CurrencyCode != "" {
		t.Fatalf("expected cleared currency, got %v/%q", cleared.CurrencyID, cleared.CurrencyCode)
	}
	if repo.syncCalls != 2 || repo.lastSync.currencyID != nil || repo.lastSync.currencyCode != "" {
		t.Fatalf("unexpected sync after clear: count=%d last=%+v", repo.syncCalls, repo.lastSync)
	}
}

func TestCustomerInheritsCurrencyFromCountryAndAllowsOverride(t *testing.T) {
	ctx := context.Background()
	idr := domain.CurrencyRef{ID: uuid.New(), Code: "IDR"}
	usd := domain.CurrencyRef{ID: uuid.New(), Code: "USD"}
	eur := domain.CurrencyRef{ID: uuid.New(), Code: "EUR"}

	countryRepo := newMemCountryRepo(idr, usd, eur)
	countryID := &domain.Country{Name: "Indonesia", CurrencyID: &idr.ID, CurrencyCode: "IDR"}
	countryUS := &domain.Country{Name: "Amerika Serikat", CurrencyID: &usd.ID, CurrencyCode: "USD"}
	_ = countryRepo.Create(ctx, countryID)
	_ = countryRepo.Create(ctx, countryUS)

	custRepo := newMemCustomerRepo()
	uc := NewCustomerUseCase(custRepo, WithCountryRepo(countryRepo))

	// Create inherits USD from Amerika Serikat.
	created, err := uc.Create(ctx, CreateCustomerDTO{
		CustomerType:  "B2C",
		Name:          "John Doe",
		CountryID:     &countryUS.ID,
		CountryName:   countryUS.Name,
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.CurrencyCode != "USD" || created.CurrencyID == nil || *created.CurrencyID != usd.ID {
		t.Fatalf("expected inherited USD, got %v/%q", created.CurrencyID, created.CurrencyCode)
	}

	// Explicit override on create is preserved.
	overrideCust, err := uc.Create(ctx, CreateCustomerDTO{
		CustomerType: "B2C",
		Name:         "Euro Buyer",
		CountryID:    &countryID.ID,
		CurrencyID:   &eur.ID,
	})
	if err != nil {
		t.Fatalf("create with override failed: %v", err)
	}
	if overrideCust.CurrencyCode != "EUR" || overrideCust.CurrencyID == nil || *overrideCust.CurrencyID != eur.ID {
		t.Fatalf("expected override EUR, got %v/%q", overrideCust.CurrencyID, overrideCust.CurrencyCode)
	}

	// Changing country without specifying currency inherits the new country's currency.
	moved, err := uc.Update(ctx, created.ID, UpdateCustomerDTO{
		CountryID: &countryID.ID,
	})
	if err != nil {
		t.Fatalf("update country failed: %v", err)
	}
	if moved.CurrencyCode != "IDR" || moved.CurrencyID == nil || *moved.CurrencyID != idr.ID {
		t.Fatalf("expected IDR after moving to Indonesia, got %v/%q", moved.CurrencyID, moved.CurrencyCode)
	}

	// Changing country WITH explicit currency keeps the explicit override.
	movedWithOverride, err := uc.Update(ctx, moved.ID, UpdateCustomerDTO{
		CountryID:  &countryUS.ID,
		CurrencyID: &eur.ID,
	})
	if err != nil {
		t.Fatalf("update country with override failed: %v", err)
	}
	if movedWithOverride.CurrencyCode != "EUR" || movedWithOverride.CurrencyID == nil || *movedWithOverride.CurrencyID != eur.ID {
		t.Fatalf("expected explicit EUR override, got %v/%q", movedWithOverride.CurrencyID, movedWithOverride.CurrencyCode)
	}
}
