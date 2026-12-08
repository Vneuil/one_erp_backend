package application

import (
	"context"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/google/uuid"
)

type fakeAssetsRepo struct {
	domain.AssetsRepository
	assets        []domain.FixedAsset
	books         []domain.AssetDepreciationBook
	postings      []domain.DepreciationPosting
	reassessments []domain.AssetReassessment
	auditLogs     []domain.AssetAuditLog
	categories    []domain.AssetCategory
}

func (r *fakeAssetsRepo) RunInTx(_ context.Context, fn func(txRepo domain.AssetsRepository) error) error {
	return fn(r)
}

func (r *fakeAssetsRepo) CreateAsset(_ context.Context, a *domain.FixedAsset) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	r.assets = append(r.assets, *a)
	return nil
}

func (r *fakeAssetsRepo) ListAllAssets(context.Context) ([]domain.FixedAsset, error) {
	return append([]domain.FixedAsset(nil), r.assets...), nil
}

func (r *fakeAssetsRepo) ListDepreciationPostings(_ context.Context, period string) ([]domain.DepreciationPosting, error) {
	return r.ListDepreciationPostingsByBook(context.Background(), nil, domain.BookTypeCommercial, period)
}

func (r *fakeAssetsRepo) ListDepreciationPostingsByBook(_ context.Context, assetID *uuid.UUID, bookType string, period string) ([]domain.DepreciationPosting, error) {
	var out []domain.DepreciationPosting
	for _, p := range r.postings {
		if assetID != nil && p.AssetID != *assetID {
			continue
		}
		pBook := p.BookType
		if pBook == "" {
			pBook = domain.BookTypeCommercial
		}
		if bookType != "" && pBook != bookType {
			continue
		}
		if period != "" && p.Period != period {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *fakeAssetsRepo) CreateDepreciationPosting(_ context.Context, p *domain.DepreciationPosting) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.BookType == "" {
		p.BookType = domain.BookTypeCommercial
	}
	r.postings = append(r.postings, *p)
	return nil
}

func (r *fakeAssetsRepo) CreateBook(_ context.Context, b *domain.AssetDepreciationBook) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	r.books = append(r.books, *b)
	return nil
}

func (r *fakeAssetsRepo) GetBook(_ context.Context, assetID uuid.UUID, bookType string) (*domain.AssetDepreciationBook, error) {
	for i := range r.books {
		if r.books[i].AssetID == assetID && r.books[i].BookType == bookType {
			c := r.books[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (r *fakeAssetsRepo) ListBooksByAsset(_ context.Context, assetID uuid.UUID) ([]domain.AssetDepreciationBook, error) {
	var out []domain.AssetDepreciationBook
	for _, b := range r.books {
		if b.AssetID == assetID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (r *fakeAssetsRepo) ListAllBooks(context.Context) ([]domain.AssetDepreciationBook, error) {
	return append([]domain.AssetDepreciationBook(nil), r.books...), nil
}

func (r *fakeAssetsRepo) UpdateBook(_ context.Context, b *domain.AssetDepreciationBook) error {
	for i := range r.books {
		if r.books[i].ID == b.ID || (r.books[i].AssetID == b.AssetID && r.books[i].BookType == b.BookType) {
			r.books[i] = *b
			return nil
		}
	}
	return nil
}

func (r *fakeAssetsRepo) CreateReassessment(_ context.Context, re *domain.AssetReassessment) error {
	if re.ID == uuid.Nil {
		re.ID = uuid.New()
	}
	if re.CreatedAt.IsZero() {
		re.CreatedAt = time.Now()
	}
	r.reassessments = append(r.reassessments, *re)
	return nil
}

func (r *fakeAssetsRepo) GetReassessmentByID(_ context.Context, id uuid.UUID) (*domain.AssetReassessment, error) {
	for i := range r.reassessments {
		if r.reassessments[i].ID == id {
			c := r.reassessments[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (r *fakeAssetsRepo) ListReassessments(_ context.Context, assetID *uuid.UUID, bookType string, status string) ([]domain.AssetReassessment, error) {
	var out []domain.AssetReassessment
	for _, re := range r.reassessments {
		if assetID != nil && re.AssetID != *assetID {
			continue
		}
		if bookType != "" && re.BookType != bookType {
			continue
		}
		if status != "" && re.Status != status {
			continue
		}
		out = append(out, re)
	}
	return out, nil
}

func (r *fakeAssetsRepo) ListApprovedReassessments(_ context.Context, assetID *uuid.UUID, bookType string) ([]domain.AssetReassessment, error) {
	return r.ListReassessments(context.Background(), assetID, bookType, domain.ReassessmentStatusApproved)
}

func (r *fakeAssetsRepo) UpdateReassessment(_ context.Context, re *domain.AssetReassessment) error {
	for i := range r.reassessments {
		if r.reassessments[i].ID == re.ID {
			r.reassessments[i] = *re
			return nil
		}
	}
	return nil
}

func (r *fakeAssetsRepo) CreateAuditLog(_ context.Context, log *domain.AssetAuditLog) error {
	if log.ID == uuid.Nil {
		log.ID = uuid.New()
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	r.auditLogs = append(r.auditLogs, *log)
	return nil
}

func (r *fakeAssetsRepo) ListAuditLogsByAsset(_ context.Context, assetID uuid.UUID) ([]domain.AssetAuditLog, error) {
	var out []domain.AssetAuditLog
	for _, l := range r.auditLogs {
		if l.AssetID == assetID {
			out = append(out, l)
		}
	}
	return out, nil
}

type fakeLedger struct {
	financeApp.LedgerPoster
	docs        map[string][]financeApp.LedgerLine
	receivables []financeApp.SubledgerDoc
}

func (l *fakeLedger) UpsertReceivable(_ context.Context, d financeApp.SubledgerDoc) error {
	l.receivables = append(l.receivables, d)
	return nil
}

func (l *fakeLedger) PostEntryOn(_ context.Context, _, doc, _ string, lines []financeApp.LedgerLine) error {
	if _, dup := l.docs[doc]; !dup {
		l.docs[doc] = lines
	}
	return nil
}

func monthsAgo(n int) string {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), 15, 0, 0, 0, 0, time.UTC).AddDate(0, -n, 0).Format("2006-01-02")
}

func newDepUC(a ...domain.FixedAsset) (AssetsUseCase, *fakeAssetsRepo, *fakeLedger) {
	repo := &fakeAssetsRepo{assets: a}
	led := &fakeLedger{docs: map[string][]financeApp.LedgerLine{}}
	return NewAssetsUseCase(repo, WithLedger(led)), repo, led
}

func asset(price float64, years int, purchased string) domain.FixedAsset {
	a := domain.FixedAsset{AssetCode: "A1", Name: "Machine", Category: "Machinery & Equipment", PurchasePrice: price, UsefulLifeYears: years, PurchaseDate: purchased, Status: "In Use"}
	a.ID = uuid.New()
	return a
}

func TestPostDepreciationSingleMonthIsIdempotent(t *testing.T) {
	uc, repo, led := newDepUC(asset(12000, 1, monthsAgo(2)))
	period := time.Now().Format("2006-01")

	res, err := uc.PostDepreciation(context.Background(), period, false)
	if err != nil || res.PostedCount != 1 || res.TotalAmount != 1000 {
		t.Fatalf("first post: %+v err=%v", res, err)
	}
	lines := led.docs["depreciation:"+repo.assets[0].ID.String()+":"+period]
	if len(lines) != 2 || lines[0].Debit != 1000 || lines[1].Credit != 1000 ||
		lines[0].AccountCode != financeApp.AccountDepreciationExpense || lines[1].AccountCode != financeApp.AccountAccumDepreciation {
		t.Fatalf("bad ledger lines: %+v", lines)
	}
	res, _ = uc.PostDepreciation(context.Background(), period, false)
	if res.PostedCount != 0 || res.AlreadyDone != 1 || len(repo.postings) != 1 {
		t.Fatalf("second post should be a no-op: %+v postings=%d", res, len(repo.postings))
	}
}

func TestPostDepreciationCatchUpStopsAtCost(t *testing.T) {
	// 3-month life bought 2 months ago: months 0..2 exist, all three get posted, then nothing more.
	uc, repo, _ := newDepUC(asset(1000, 0, monthsAgo(2)))
	repo.assets[0].UsefulLifeYears = 1
	repo.assets[0].PurchasePrice = 1001 // 83.42/month -> not evenly divisible, last month must be capped
	period := time.Now().Format("2006-01")

	res, err := uc.PostDepreciation(context.Background(), period, true)
	if err != nil || res.PostedCount != 3 {
		t.Fatalf("catch-up should post 3 months: %+v err=%v", res, err)
	}

	// A fully depreciated asset posts nothing further.
	full := asset(120, 1, monthsAgo(11))
	uc2, repo2, _ := newDepUC(full)
	for i := 0; i < 12; i++ {
		m := time.Now().AddDate(0, -11+i, 0).Format("2006-01")
		repo2.postings = append(repo2.postings, domain.DepreciationPosting{AssetID: full.ID, BookType: domain.BookTypeCommercial, Period: m, Amount: 10})
	}
	res, _ = uc2.PostDepreciation(context.Background(), time.Now().Format("2006-01"), true)
	if res.PostedCount != 0 {
		t.Fatalf("fully depreciated asset must not post: %+v", res)
	}
}

func TestPostDepreciationSkipsDisposedAndFutureAssets(t *testing.T) {
	disposed := asset(1200, 1, monthsAgo(1))
	disposed.Status = "Disposed"
	future := asset(1200, 1, time.Now().AddDate(0, 3, 0).Format("2006-01-02"))
	uc, _, _ := newDepUC(disposed, future)

	res, err := uc.PostDepreciation(context.Background(), time.Now().Format("2006-01"), true)
	if err != nil || res.PostedCount != 0 {
		t.Fatalf("nothing should post: %+v err=%v", res, err)
	}
	if _, err := uc.PostDepreciation(context.Background(), time.Now().AddDate(0, 2, 0).Format("2006-01"), false); err == nil {
		t.Fatal("future period must be rejected")
	}
	if _, err := uc.PostDepreciation(context.Background(), "2026/01", false); err == nil {
		t.Fatal("bad period format must be rejected")
	}
}

func TestDepreciationReportBookValue(t *testing.T) {
	a := asset(12000, 1, monthsAgo(1))
	uc, repo, _ := newDepUC(a)
	period := time.Now().Format("2006-01")
	if _, err := uc.PostDepreciation(context.Background(), period, true); err != nil {
		t.Fatal(err)
	}
	rep, err := uc.DepreciationReport(context.Background(), period)
	if err != nil || len(rep.Lines) != 1 {
		t.Fatalf("report: %+v err=%v", rep, err)
	}
	l := rep.Lines[0]
	if l.PostedInPeriod != 1000 || l.AccumulatedPosted != 2000 || l.BookValue != 10000 || l.UnpostedMonths != 0 {
		t.Fatalf("bad line: %+v", l)
	}
	_ = repo
}

func (r *fakeAssetsRepo) ListCategories(_ context.Context) ([]domain.AssetCategory, error) {
	return append([]domain.AssetCategory(nil), r.categories...), nil
}

func (r *fakeAssetsRepo) GetCategoryByValue(_ context.Context, v string) (*domain.AssetCategory, error) {
	for i := range r.categories {
		if r.categories[i].Value == v {
			c := r.categories[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (r *fakeAssetsRepo) CreateCategory(_ context.Context, c *domain.AssetCategory) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	r.categories = append(r.categories, *c)
	return nil
}
