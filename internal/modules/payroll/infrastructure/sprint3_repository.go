package infrastructure

import (
	"context"
	"errors"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type sprint3PayrollRepository struct {
	db *gorm.DB
}

func NewSprint3PayrollRepository(db *gorm.DB) domain.Sprint3PayrollRepository {
	return &sprint3PayrollRepository{db: db}
}

func (r *sprint3PayrollRepository) GetConfig(ctx context.Context) (*domain.PayrollConfig, error) {
	var found []domain.PayrollConfig
	if err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PayrollConfig{})).
		Order("created_at asc").Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		def := domain.DefaultPayrollConfig()
		return &def, nil
	}
	return &found[0], nil
}

func (r *sprint3PayrollRepository) SaveConfig(ctx context.Context, cfg *domain.PayrollConfig) error {
	if cfg.ID == uuid.Nil {
		tenantctx.SetTenantID(ctx, &cfg.TenantID)
		return r.db.WithContext(ctx).Create(cfg).Error
	}
	return r.db.WithContext(ctx).Save(cfg).Error
}

func (r *sprint3PayrollRepository) ListAllowances(ctx context.Context, employeeID *uuid.UUID) ([]domain.EmployeeAllowance, error) {
	var out []domain.EmployeeAllowance
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.EmployeeAllowance{}))
	if employeeID != nil {
		q = q.Where("employee_id = ?", *employeeID)
	}
	err := q.Order("created_at asc").Find(&out).Error
	return out, err
}

func (r *sprint3PayrollRepository) ReplaceEmployeeAllowances(ctx context.Context, employeeID uuid.UUID, items []domain.EmployeeAllowance) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("employee_id = ?", employeeID).Delete(&domain.EmployeeAllowance{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].EmployeeID = employeeID
			tenantctx.SetTenantID(ctx, &items[i].TenantID)
			if err := tx.Create(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *sprint3PayrollRepository) CreateShipmentBonus(ctx context.Context, b *domain.ShipmentBonus) error {
	tenantctx.SetTenantID(ctx, &b.TenantID)
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *sprint3PayrollRepository) GetShipmentBonusByID(ctx context.Context, id uuid.UUID) (*domain.ShipmentBonus, error) {
	var b domain.ShipmentBonus
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ShipmentBonus{})).
		Where("id = ?", id).First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *sprint3PayrollRepository) ListShipmentBonuses(ctx context.Context, period string, employeeID *uuid.UUID) ([]domain.ShipmentBonus, error) {
	var out []domain.ShipmentBonus
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ShipmentBonus{}))
	if period != "" {
		q = q.Where("period = ?", period)
	}
	if employeeID != nil {
		q = q.Where("employee_id = ?", *employeeID)
	}
	err := q.Order("shipment_date desc, created_at desc").Find(&out).Error
	return out, err
}

func (r *sprint3PayrollRepository) UpdateShipmentBonus(ctx context.Context, b *domain.ShipmentBonus) error {
	return r.db.WithContext(ctx).Save(b).Error
}

func (r *sprint3PayrollRepository) DeleteShipmentBonus(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ShipmentBonus{})).
		Where("id = ?", id).Delete(&domain.ShipmentBonus{}).Error
}

func (r *sprint3PayrollRepository) UpsertTeladanReward(ctx context.Context, item *domain.TeladanReward) error {
	var existing domain.TeladanReward
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TeladanReward{})).
		Where("employee_id = ? AND reward_type = ? AND period_label = ?", item.EmployeeID, item.RewardType, item.PeriodLabel).
		First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && existing.ID != uuid.Nil {
		existing.OnTimeDays = item.OnTimeDays
		existing.LateCount = item.LateCount
		existing.AbsentCount = item.AbsentCount
		existing.BonusAmount = item.BonusAmount
		existing.EmployeeName = item.EmployeeName
		existing.Department = item.Department
		if existing.Status == "ELIGIBLE" {
			existing.IsPopupActive = item.IsPopupActive
		}
		return r.db.WithContext(ctx).Save(&existing).Error
	}
	tenantctx.SetTenantID(ctx, &item.TenantID)
	return r.db.WithContext(ctx).Create(item).Error
}

func (r *sprint3PayrollRepository) GetTeladanRewardByID(ctx context.Context, id uuid.UUID) (*domain.TeladanReward, error) {
	var item domain.TeladanReward
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TeladanReward{})).
		Where("id = ?", id).First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *sprint3PayrollRepository) ListTeladanRewards(ctx context.Context, periodLabel string, employeeID *uuid.UUID) ([]domain.TeladanReward, error) {
	var out []domain.TeladanReward
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TeladanReward{}))
	if periodLabel != "" {
		q = q.Where("period_label = ?", periodLabel)
	}
	if employeeID != nil {
		q = q.Where("employee_id = ?", *employeeID)
	}
	err := q.Order("end_month desc, on_time_days desc").Find(&out).Error
	return out, err
}

func (r *sprint3PayrollRepository) ListActiveTeladanBanners(ctx context.Context, employeeID uuid.UUID) ([]domain.TeladanReward, error) {
	var out []domain.TeladanReward
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.TeladanReward{})).
		Where("employee_id = ? AND is_popup_active = ? AND status IN ?", employeeID, true, []string{"ELIGIBLE", "APPROVED", "PAID_IN_PAYROLL"}).
		Order("created_at desc").
		Find(&out).Error
	return out, err
}

func (r *sprint3PayrollRepository) UpdateTeladanReward(ctx context.Context, item *domain.TeladanReward) error {
	return r.db.WithContext(ctx).Save(item).Error
}

func (r *sprint3PayrollRepository) CreateRegulation(ctx context.Context, reg *domain.CompanyRegulation) error {
	tenantctx.SetTenantID(ctx, &reg.TenantID)
	return r.db.WithContext(ctx).Create(reg).Error
}

func (r *sprint3PayrollRepository) GetRegulationByID(ctx context.Context, id uuid.UUID) (*domain.CompanyRegulation, error) {
	var reg domain.CompanyRegulation
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CompanyRegulation{})).
		Where("id = ?", id).First(&reg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &reg, nil
}

func (r *sprint3PayrollRepository) ListRegulations(ctx context.Context, visibleToEmployeesOnly bool) ([]domain.CompanyRegulation, error) {
	var out []domain.CompanyRegulation
	q := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CompanyRegulation{}))
	if visibleToEmployeesOnly {
		q = q.Where("is_active = ? AND is_visible_to_employees = ?", true, true)
	}
	err := q.Order("effective_date desc, created_at desc").Find(&out).Error
	return out, err
}

func (r *sprint3PayrollRepository) UpdateRegulation(ctx context.Context, reg *domain.CompanyRegulation) error {
	return r.db.WithContext(ctx).Save(reg).Error
}

func (r *sprint3PayrollRepository) DeleteRegulation(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CompanyRegulation{})).
		Where("id = ?", id).Delete(&domain.CompanyRegulation{}).Error
}

func (r *sprint3PayrollRepository) ListEntriesFiltered(ctx context.Context, period, payCycle, entryCategory, search string, page, perPage int) ([]domain.PayrollEntry, int64, error) {
	var entries []domain.PayrollEntry
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PayrollEntry{}))
	if period != "" {
		db = db.Where("period = ?", period)
	}
	if payCycle != "" {
		db = db.Where("pay_cycle = ?", payCycle)
	}
	if entryCategory != "" {
		db = db.Where("entry_category = ?", entryCategory)
	}
	if search != "" {
		p := "%" + search + "%"
		db = db.Where("employee_name ILIKE ? OR n_ip ILIKE ? OR department ILIKE ?", p, p, p)
	}
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	err := db.Order("created_at desc").Offset((page - 1) * perPage).Limit(perPage).Find(&entries).Error
	return entries, total, err
}

func (r *sprint3PayrollRepository) FindEntryByEmpPeriodCategory(ctx context.Context, employeeID uuid.UUID, period, payCycle, entryCategory string) (*domain.PayrollEntry, error) {
	var e domain.PayrollEntry
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PayrollEntry{})).
		Where("employee_id = ? AND period = ? AND pay_cycle = ? AND entry_category = ?", employeeID, period, payCycle, entryCategory).
		First(&e).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}
