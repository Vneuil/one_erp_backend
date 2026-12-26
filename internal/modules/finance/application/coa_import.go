package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type ImportAccountRowDTO struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Category   string `json:"category,omitempty"`
	ParentCode string `json:"parentCode,omitempty"`
	Currency   string `json:"currency,omitempty"`
	IsHeader   bool   `json:"isHeader,omitempty"`
	IsCashBank bool   `json:"isCashBank,omitempty"`
	IsActive   *bool  `json:"isActive,omitempty"`
}

type ImportAccountsDTO struct {
	Mode   string                `json:"mode"` // skip | upsert
	DryRun bool                  `json:"dryRun,omitempty"`
	Rows   []ImportAccountRowDTO `json:"rows"`
}

type ImportAccountErrorDTO struct {
	Row     int    `json:"row"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ImportAccountsResultDTO struct {
	Total   int                     `json:"total"`
	Created int                     `json:"created"`
	Updated int                     `json:"updated"`
	Skipped int                     `json:"skipped"`
	Errors  []ImportAccountErrorDTO `json:"errors,omitempty"`
	DryRun  bool                    `json:"dryRun"`
}

var validAccountTypes = map[string]bool{
	"asset": true, "liability": true, "equity": true, "revenue": true, "expense": true,
}

func normalizeAccountType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "asset", "aset", "aktiva", "harta":
		return "asset"
	case "liability", "liabilitas", "hutang", "kewajiban":
		return "liability"
	case "equity", "ekuitas", "modal":
		return "equity"
	case "revenue", "pendapatan", "penjualan", "income":
		return "revenue"
	case "expense", "beban", "biaya":
		return "expense"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func (uc *financeUseCase) ImportAccounts(ctx context.Context, dto ImportAccountsDTO) (*ImportAccountsResultDTO, error) {
	if len(dto.Rows) == 0 {
		return nil, apperrors.NewBadRequest("Minimal 1 baris COA harus diunggah")
	}
	mode := strings.ToLower(strings.TrimSpace(dto.Mode))
	if mode == "" {
		mode = "skip"
	}
	if mode != "skip" && mode != "upsert" {
		return nil, apperrors.NewBadRequest("Mode import harus 'skip' atau 'upsert'")
	}

	existing, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load existing accounts")
	}
	byCode := make(map[string]*domain.Account, len(existing))
	for i := range existing {
		byCode[strings.TrimSpace(existing[i].Code)] = &existing[i]
	}

	res := &ImportAccountsResultDTO{
		Total:  len(dto.Rows),
		DryRun: dto.DryRun,
	}

	type pendingParent struct {
		code       string
		parentCode string
		row        int
	}
	var parents []pendingParent

	// Pass 1: validate and create/update/skip accounts without parent link.
	for i, r := range dto.Rows {
		rowNum := i + 1
		code := strings.TrimSpace(r.Code)
		name := strings.TrimSpace(r.Name)
		accType := normalizeAccountType(r.Type)
		if code == "" || name == "" {
			res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: rowNum, Code: code, Message: "Kode dan nama akun wajib diisi"})
			continue
		}
		if !validAccountTypes[accType] {
			res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: rowNum, Code: code, Message: fmt.Sprintf("Tipe akun %q tidak valid (asset/liability/equity/revenue/expense)", r.Type)})
			continue
		}
		cat := strings.TrimSpace(r.Category)
		if cat != "" {
			c, err := validCategory(cat)
			if err != nil {
				res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: rowNum, Code: code, Message: err.Error()})
				continue
			}
			cat = c
		}
		curr := strings.ToUpper(strings.TrimSpace(r.Currency))
		if curr == "" {
			curr = "IDR"
		}
		isActive := true
		if r.IsActive != nil {
			isActive = *r.IsActive
		}

		if cur, exists := byCode[code]; exists {
			if mode == "skip" {
				res.Skipped++
				continue
			}
			if !dto.DryRun {
				cur.Name = name
				cur.Type = accType
				cur.Currency = curr
				cur.IsHeader = r.IsHeader
				cur.IsCashBank = r.IsCashBank
				cur.IsActive = isActive
				if cat != "" {
					cur.Category = cat
				}
				if err := uc.repo.UpdateAccount(ctx, cur); err != nil {
					res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: rowNum, Code: code, Message: "Gagal memperbarui: " + err.Error()})
					continue
				}
			}
			res.Updated++
			if strings.TrimSpace(r.ParentCode) != "" {
				parents = append(parents, pendingParent{code: code, parentCode: strings.TrimSpace(r.ParentCode), row: rowNum})
			}
			continue
		}

		acc := &domain.Account{
			Code:       code,
			Name:       name,
			Type:       accType,
			Category:   cat,
			Currency:   curr,
			IsHeader:   r.IsHeader,
			IsCashBank: r.IsCashBank,
			IsActive:   isActive,
		}
		if !dto.DryRun {
			if err := uc.repo.CreateAccount(ctx, acc); err != nil {
				res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: rowNum, Code: code, Message: "Gagal menyimpan: " + err.Error()})
				continue
			}
		} else {
			acc.ID = uuid.New()
		}
		byCode[code] = acc
		res.Created++
		if strings.TrimSpace(r.ParentCode) != "" {
			parents = append(parents, pendingParent{code: code, parentCode: strings.TrimSpace(r.ParentCode), row: rowNum})
		}
	}

	// Pass 2: resolve parentCode -> parentId.
	if !dto.DryRun {
		for _, p := range parents {
			child := byCode[p.code]
			parent := byCode[p.parentCode]
			if child == nil {
				continue
			}
			if parent == nil {
				res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: p.row, Code: p.code, Message: fmt.Sprintf("Parent code %q tidak ditemukan", p.parentCode)})
				continue
			}
			if parent.ID == child.ID {
				continue
			}
			if child.ParentID == nil || *child.ParentID != parent.ID {
				child.ParentID = &parent.ID
				if err := uc.repo.UpdateAccount(ctx, child); err != nil {
					res.Errors = append(res.Errors, ImportAccountErrorDTO{Row: p.row, Code: p.code, Message: "Gagal menetapkan parent: " + err.Error()})
				}
			}
		}
	}
	return res, nil
}
