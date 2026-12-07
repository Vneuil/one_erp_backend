package infrastructure

import (
	"context"
	"strings"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"gorm.io/gorm"
)

type exchangeRateProvider struct {
	repo *currencyRepository
}

func NewExchangeRateProvider(db *gorm.DB) financeApp.ExchangeRateProvider {
	return &exchangeRateProvider{repo: &currencyRepository{db: db}}
}

func (p *exchangeRateProvider) GetLatestRate(ctx context.Context, currencyCode, asOfDate string) (float64, error) {
	code := strings.ToUpper(strings.TrimSpace(currencyCode))
	if code == "" || code == "IDR" {
		return 1, nil
	}
	r, err := p.repo.GetLatestRate(ctx, code, asOfDate)
	if err != nil || r == nil {
		return 0, err
	}
	return r.RateToBase, nil
}
