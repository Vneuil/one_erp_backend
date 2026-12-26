package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type memBankingRepo struct {
	banks          map[uuid.UUID]domain.Bank
	accounts       map[uuid.UUID]domain.BankAccount
	statementLines map[uuid.UUID]domain.BankStatementLine
	glInfos        map[uuid.UUID]domain.GLAccountInfo
	glMutations    []domain.GLMutationLine
}

func newMemBankingRepo() *memBankingRepo {
	return &memBankingRepo{
		banks:          map[uuid.UUID]domain.Bank{},
		accounts:       map[uuid.UUID]domain.BankAccount{},
		statementLines: map[uuid.UUID]domain.BankStatementLine{},
		glInfos:        map[uuid.UUID]domain.GLAccountInfo{},
	}
}

func (r *memBankingRepo) CreateBank(_ context.Context, b *domain.Bank) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	r.banks[b.ID] = *b
	return nil
}

func (r *memBankingRepo) GetBankByID(_ context.Context, id uuid.UUID) (*domain.Bank, error) {
	b, ok := r.banks[id]
	if !ok {
		return nil, nil
	}
	cp := b
	return &cp, nil
}

func (r *memBankingRepo) GetBankByCode(_ context.Context, code string) (*domain.Bank, error) {
	for _, b := range r.banks {
		if strings.EqualFold(b.Code, strings.TrimSpace(code)) {
			cp := b
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memBankingRepo) ListBanks(_ context.Context, search string, activeOnly bool) ([]domain.Bank, error) {
	var out []domain.Bank
	for _, b := range r.banks {
		if activeOnly && !b.IsActive {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(b.Name+b.Code), strings.ToLower(search)) {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *memBankingRepo) UpdateBank(_ context.Context, b *domain.Bank) error {
	r.banks[b.ID] = *b
	return nil
}

func (r *memBankingRepo) CreateBankAccount(_ context.Context, a *domain.BankAccount) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	r.accounts[a.ID] = *a
	return nil
}

func (r *memBankingRepo) GetBankAccountByID(_ context.Context, id uuid.UUID) (*domain.BankAccount, error) {
	a, ok := r.accounts[id]
	if !ok {
		return nil, nil
	}
	cp := a
	return &cp, nil
}

func (r *memBankingRepo) GetBankAccountByVoucherPrefix(_ context.Context, prefix string) (*domain.BankAccount, error) {
	for _, a := range r.accounts {
		if strings.EqualFold(a.VoucherPrefix, strings.TrimSpace(prefix)) {
			cp := a
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memBankingRepo) ListBankAccounts(_ context.Context, _ types.PaginationQuery) ([]domain.BankAccount, int64, error) {
	out := make([]domain.BankAccount, 0, len(r.accounts))
	for _, a := range r.accounts {
		out = append(out, a)
	}
	return out, int64(len(out)), nil
}

func (r *memBankingRepo) ListAllBankAccounts(_ context.Context, activeOnly bool) ([]domain.BankAccount, error) {
	var out []domain.BankAccount
	for _, a := range r.accounts {
		if activeOnly && (!a.IsActive || a.Status != "active") {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *memBankingRepo) UpdateBankAccount(_ context.Context, a *domain.BankAccount) error {
	r.accounts[a.ID] = *a
	return nil
}

func (r *memBankingRepo) CountBankAccounts(_ context.Context) (int64, error) {
	return int64(len(r.accounts)), nil
}

func (r *memBankingRepo) CreateBankStatementLine(_ context.Context, l *domain.BankStatementLine) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	r.statementLines[l.ID] = *l
	return nil
}

func (r *memBankingRepo) CreateBankStatementLines(_ context.Context, lines []domain.BankStatementLine) error {
	for i := range lines {
		if lines[i].ID == uuid.Nil {
			lines[i].ID = uuid.New()
		}
		r.statementLines[lines[i].ID] = lines[i]
	}
	return nil
}

func (r *memBankingRepo) GetBankStatementLineByID(_ context.Context, id uuid.UUID) (*domain.BankStatementLine, error) {
	l, ok := r.statementLines[id]
	if !ok {
		return nil, nil
	}
	return &l, nil
}

func (r *memBankingRepo) ListBankStatementLines(_ context.Context, bankAccountID uuid.UUID, _ types.PaginationQuery) ([]domain.BankStatementLine, int64, error) {
	var out []domain.BankStatementLine
	for _, l := range r.statementLines {
		if l.BankAccountID == bankAccountID {
			out = append(out, l)
		}
	}
	return out, int64(len(out)), nil
}

func (r *memBankingRepo) ListUnreconciledStatementLines(_ context.Context, bankAccountID uuid.UUID) ([]domain.BankStatementLine, error) {
	var out []domain.BankStatementLine
	for _, l := range r.statementLines {
		if l.BankAccountID == bankAccountID && !l.IsReconciled {
			out = append(out, l)
		}
	}
	return out, nil
}

func (r *memBankingRepo) CountUnreconciledStatementLinesAsOf(_ context.Context, bankAccountID uuid.UUID, asOf string) (int64, error) {
	var cnt int64
	for _, l := range r.statementLines {
		if l.BankAccountID == bankAccountID && !l.IsReconciled && (asOf == "" || l.TransactionDate <= asOf) {
			cnt++
		}
	}
	return cnt, nil
}

func (r *memBankingRepo) UpdateBankStatementLine(_ context.Context, l *domain.BankStatementLine) error {
	r.statementLines[l.ID] = *l
	return nil
}

func (r *memBankingRepo) CountUnreconciledStatementLines(_ context.Context, bankAccountID uuid.UUID) (int64, error) {
	var cnt int64
	for _, l := range r.statementLines {
		if l.BankAccountID == bankAccountID && !l.IsReconciled {
			cnt++
		}
	}
	return cnt, nil
}

func (r *memBankingRepo) FindCandidateJournalLines(_ context.Context, _ uuid.UUID) ([]domain.JournalLineCandidate, error) {
	return nil, nil
}

func (r *memBankingRepo) GetJournalLineByID(_ context.Context, _ uuid.UUID) (*domain.JournalLineCandidate, error) {
	return nil, nil
}

func (r *memBankingRepo) GetGLAccountsByIDs(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.GLAccountInfo, error) {
	out := make(map[uuid.UUID]domain.GLAccountInfo)
	for _, id := range ids {
		if info, ok := r.glInfos[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}

func (r *memBankingRepo) SumPostedByGLAccountIDs(_ context.Context, glAccountIDs []uuid.UUID, from, to string) (map[uuid.UUID]domain.GLAccountTotals, error) {
	wanted := map[uuid.UUID]bool{}
	for _, id := range glAccountIDs {
		wanted[id] = true
	}
	out := map[uuid.UUID]domain.GLAccountTotals{}
	for _, m := range r.glMutations {
		if !wanted[m.AccountID] {
			continue
		}
		if from != "" && m.Date < from {
			continue
		}
		if to != "" && m.Date > to {
			continue
		}
		t := out[m.AccountID]
		t.AccountID = m.AccountID
		t.TotalDebit += m.Debit
		t.TotalCredit += m.Credit
		if m.DebitFC > 0 {
			t.DebitFC += m.DebitFC
		} else {
			t.DebitFC += m.Debit
		}
		if m.CreditFC > 0 {
			t.CreditFC += m.CreditFC
		} else {
			t.CreditFC += m.Credit
		}
		t.LineCount++
		out[m.AccountID] = t
	}
	return out, nil
}

func (r *memBankingRepo) ListGLMutations(_ context.Context, glAccountIDs []uuid.UUID, from, to string) ([]domain.GLMutationLine, error) {
	wanted := map[uuid.UUID]bool{}
	for _, id := range glAccountIDs {
		wanted[id] = true
	}
	var out []domain.GLMutationLine
	for _, m := range r.glMutations {
		if !wanted[m.AccountID] {
			continue
		}
		if from != "" && m.Date < from {
			continue
		}
		if to != "" && m.Date > to {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

type fakeGLProvisioner struct {
	repo *memBankingRepo
	seq  int
}

func (f *fakeGLProvisioner) ProvisionCashBankGLAccount(_ context.Context, req ProvisionGLInput) (uuid.UUID, string, string, error) {
	f.seq++
	id := uuid.New()
	code := "1030"
	switch req.AccountType {
	case "cash":
		code = "1010"
	case "credit_card":
		code = "1090"
	default:
		if req.Currency != "IDR" {
			code = "1070"
		}
	}
	f.repo.glInfos[id] = domain.GLAccountInfo{ID: id, Code: code, Name: req.Name}
	return id, code, req.Name, nil
}

func (f *fakeGLProvisioner) SyncCashBankGL(_ context.Context, id uuid.UUID, name, _ string) error {
	info := f.repo.glInfos[id]
	info.Name = name
	f.repo.glInfos[id] = info
	return nil
}

func (f *fakeGLProvisioner) PostOpeningBalance(_ context.Context, glAccountCode, currency string, openingFC, openingRate, openingIDR float64, date, sourceDoc, memo string) error {
	var glID uuid.UUID
	for id, info := range f.repo.glInfos {
		if info.Code == glAccountCode {
			glID = id
			break
		}
	}
	m := domain.GLMutationLine{
		JournalEntryID: uuid.New(),
		AccountID:      glID,
		Date:           date,
		EntryNumber:    "OB-001-1226",
		JournalType:    "OB",
		Memo:           memo,
		SourceDoc:      sourceDoc,
		SourceType:     "opening_balance",
		Currency:       currency,
		ExchangeRate:   openingRate,
	}
	if openingIDR >= 0 {
		m.Debit = openingIDR
		m.DebitFC = openingFC
	} else {
		m.Credit = -openingIDR
		m.CreditFC = -openingFC
	}
	f.repo.glMutations = append(f.repo.glMutations, m)
	return nil
}

type fakeCurrVal struct{}

func (fakeCurrVal) IsCurrencyActive(_ context.Context, code string) (bool, error) {
	return code == "IDR" || code == "USD", nil
}
func (fakeCurrVal) GetLatestRate(_ context.Context, code, _ string) (float64, error) {
	if code == "USD" {
		return 16000, nil
	}
	return 1, nil
}

func TestSeedInitialDataIsNoOp(t *testing.T) {
	repo := newMemBankingRepo()
	uc := NewBankingUseCase(repo)
	if err := uc.SeedInitialData(context.Background()); err != nil {
		t.Fatal(err)
	}
	if cnt, _ := repo.CountBankAccounts(context.Background()); cnt != 0 {
		t.Fatalf("expected 0 seeded accounts, got %d", cnt)
	}
}

func TestMasterBankAndThreeAccountTypesWithSummaries(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	prov := &fakeGLProvisioner{repo: repo}
	uc := NewBankingUseCase(repo, WithGLProvisioner(prov), WithCurrencyValidator(fakeCurrVal{}))

	// Create Master Bank
	mandiri, err := uc.CreateBank(ctx, CreateBankDTO{Code: "MANDIRI", Name: "PT Bank Mandiri (Persero) Tbk", ShortName: "Mandiri", SwiftCode: "BMRIIDJA"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.CreateBank(ctx, CreateBankDTO{Code: "mandiri", Name: "Duplicate"}); err == nil {
		t.Fatal("expected conflict on duplicate bank code")
	}

	// Bank type requires BankID or BankName
	if _, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{Type: "bank", AccountNumber: "123"}); err == nil {
		t.Fatal("expected error when bank account has no bankId/bankName")
	}

	// 1) Cash account
	kas, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type: "cash", Code: "KASOPS", Name: "Kas Operasional", VoucherPrefix: "KASOPS",
		OpeningBalance: 5_000_000, OpeningDate: "2026-12-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if kas.GLAccountCode != "1010" || kas.CurrentBalance != 5_000_000 {
		t.Fatalf("unexpected cash account: %+v", kas)
	}

	// 2) USD Bank account
	usdAcc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type: "bank", BankID: &mandiri.ID, Code: "MDRUSD", Name: "Mandiri USD Ekspor",
		AccountNumber: "14200999888", Currency: "USD", VoucherPrefix: "MDRUSD",
		OpeningBalanceFC: 1000, OpeningRate: 16000, OpeningDate: "2026-12-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if usdAcc.GLAccountCode != "1070" || usdAcc.CurrentBalanceFC != 1000 || usdAcc.CurrentBalance != 16_000_000 {
		t.Fatalf("unexpected USD account: %+v", usdAcc)
	}

	// Duplicate voucher prefix rejected
	if _, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type: "cash", Name: "Kas Lain", VoucherPrefix: "KASOPS",
	}); err == nil {
		t.Fatal("expected conflict on duplicate voucherPrefix")
	}

	// 3) Credit Card account
	cc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type: "credit_card", BankID: &mandiri.ID, Code: "CCMDR", Name: "Kartu Kredit Mandiri",
		AccountNumber: "4111-xxxx-9999", VoucherPrefix: "CCMDR", CreditLimit: 50_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cc.GLAccountCode != "1090" {
		t.Fatalf("expected credit card GL 1090, got %s", cc.GLAccountCode)
	}

	// Add a December inflow on USD account
	repo.glMutations = append(repo.glMutations, domain.GLMutationLine{
		JournalEntryID: uuid.New(),
		AccountID:      *usdAcc.LinkedGLAccountID,
		Date:           "2026-12-10",
		EntryNumber:    "MDRUSD-BM-001-1226",
		JournalType:    "BM",
		SourceType:     "sales_invoice",
		Currency:       "USD",
		ExchangeRate:   16200,
		Debit:          8_100_000,
		DebitFC:        500,
	})

	sum, err := uc.GetAccountSummary(ctx, usdAcc.ID, "2026-12-05", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if sum.OpeningFC != 1000 || sum.TotalInFC != 500 || sum.ClosingFC != 1500 || sum.ClosingIDR != 24_100_000 {
		t.Fatalf("unexpected USD account summary: %+v", sum)
	}

	bankSum, err := uc.GetBankSummary(ctx, mandiri.ID, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(bankSum.Accounts) != 2 || bankSum.TotalClosingIDR != 24_100_000 {
		t.Fatalf("unexpected bank summary: %+v", bankSum)
	}

	ov, err := uc.GetOverviewSummary(ctx, "2026-12-01", "2026-12-31", "bank")
	if err != nil {
		t.Fatal(err)
	}
	if ov.TotalClosingIDR != 29_100_000 || len(ov.ByAccount) != 3 {
		t.Fatalf("unexpected overview summary: %+v", ov)
	}
}

func TestUpdateTypeAndCurrency(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}))

	empty, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{Type: "cash", Name: "Kas Kosong", VoucherPrefix: "KSG"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.UpdateBankAccount(ctx, empty.ID, CreateBankAccountDTO{Currency: "CNY"}); err == nil {
		t.Fatal("expected inactive currency to be rejected")
	}
	got, err := uc.UpdateBankAccount(ctx, empty.ID, CreateBankAccountDTO{Type: "bank", BankName: "BCA", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "bank" || got.Currency != "USD" {
		t.Fatalf("expected bank/USD, got %s/%s", got.Type, got.Currency)
	}

	used, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{Type: "credit_card", BankName: "BCA", AccountNumber: "9999", Name: "Kartu Isi", VoucherPrefix: "ISI", OpeningBalance: 1000})
	if err != nil {
		t.Fatal(err)
	}
	changed, err := uc.UpdateBankAccount(ctx, used.ID, CreateBankAccountDTO{Type: "bank", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.Type != "bank" || changed.Currency != "USD" || changed.OpeningBalance != 1000 {
		t.Fatalf("expected bank/USD with opening balance kept, got %s/%s/%v", changed.Type, changed.Currency, changed.OpeningBalance)
	}
}

func TestUpdatePostsOpeningBalanceOnce(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}))

	acc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{Type: "cash", Name: "Kas Baru", VoucherPrefix: "BARU"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := uc.UpdateBankAccount(ctx, acc.ID, CreateBankAccountDTO{Currency: "USD", OpeningBalanceFC: 100, OpeningRate: 16000, OpeningDate: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if got.OpeningBalance != 1_600_000 || got.CurrentBalance != 1_600_000 || got.CurrentBalanceFC != 100 || !got.HasTransactions {
		t.Fatalf("opening balance not saved and posted: %+v", got)
	}

	again, err := uc.UpdateBankAccount(ctx, acc.ID, CreateBankAccountDTO{OpeningBalanceFC: 999, OpeningRate: 16000, OpeningDate: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if again.OpeningBalanceFC != 100 || len(repo.glMutations) != 1 {
		t.Fatalf("opening balance must be locked after posting: %+v (%d entries)", again, len(repo.glMutations))
	}
}

func TestUpdateRenamesLinkedGLAccount(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}))

	acc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{Type: "cash", Name: "Kas Lama", VoucherPrefix: "LAMA"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := uc.UpdateBankAccount(ctx, acc.ID, CreateBankAccountDTO{Name: "Kas Baru"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.GLAccountName != "Kas Baru" {
		t.Fatalf("nama akun GL = %q, ingin %q", updated.GLAccountName, "Kas Baru")
	}
}
