package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// LogStep records units finishing one routing step. A step can only be given
// units the previous step has already passed (the first step: the order
// quantity), and only while the order is released or in progress.
func (uc *manufacturingUseCase) LogStep(ctx context.Context, orderID, stepID uuid.UUID, dto LogStepDTO) (*ProductionOrderResponseDTO, error) {
	if dto.Quantity <= 0 {
		return nil, apperrors.NewBadRequest("quantity must be positive")
	}
	date := dto.Date
	today := time.Now().Format("2006-01-02")
	if date == "" {
		date = today
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, apperrors.NewBadRequest("date must be YYYY-MM-DD")
	}
	if date > today {
		return nil, apperrors.NewBadRequest("date cannot be in the future")
	}

	var result *domain.ProductionOrder
	var stepSnapshot domain.ProductionStep
	var stepLog *domain.ProductionStepLog
	err := uc.repo.WithTransaction(ctx, func(tx domain.ManufacturingRepository) error {
		o, err := tx.GetOrderByID(ctx, orderID)
		if err != nil {
			return apperrors.NewInternal(err, "Failed to get production order")
		}
		if o == nil {
			return apperrors.NewNotFound("Production order not found")
		}
		if o.Status != domain.OrderReleased && o.Status != domain.OrderInProgress {
			return apperrors.NewConflict("Process output can only be logged on released or in-progress production orders")
		}
		idx := -1
		for i := range o.Steps {
			if o.Steps[i].ID == stepID {
				idx = i
			}
		}
		if idx < 0 {
			return apperrors.NewNotFound("Process step not found on this order")
		}
		step := &o.Steps[idx]
		if step.IsSkipped || step.Status == domain.StepSkipped {
			return apperrors.NewBadRequest(fmt.Sprintf("Tahap '%s' telah dilewati (skipped) dan tidak dapat dicatat outputnya", step.Name))
		}

		upstream := o.QuantityToProduce
		where := "the order quantity"
		for prevIdx := idx - 1; prevIdx >= 0; prevIdx-- {
			prevStep := &o.Steps[prevIdx]
			if !prevStep.IsSkipped && prevStep.Status != domain.StepSkipped {
				upstream = prevStep.QuantityDone
				where = fmt.Sprintf("what step %d (%s) has finished", prevIdx+1, prevStep.Name)
				if prevStep.RequiresQCPass && !prevStep.QCPassed {
					return apperrors.NewBadRequest(fmt.Sprintf("Tahap ini diblokir: Tahap '%s' memerlukan uji QC LULUS terlebih dahulu (BRL-03).", prevStep.Name))
				}
				break
			}
		}
		if allowed := upstream - step.QuantityDone; dto.Quantity > allowed {
			return apperrors.NewBadRequest(fmt.Sprintf("Only %d units can still be logged on %s: that is limited by %s", max(allowed, 0), step.Name, where))
		}

		step.QuantityDone += dto.Quantity
		if step.StartedDate == "" {
			step.StartedDate = date
		}
		if step.QuantityDone >= o.QuantityToProduce {
			step.Status, step.CompletedDate = domain.StepDone, date
		} else {
			step.Status = domain.StepInProgress
		}
		if err := tx.UpdateStep(ctx, step); err != nil {
			return apperrors.NewInternal(err, "Failed to update the process step")
		}
		stepLog = &domain.ProductionStepLog{OrderID: o.ID, StepID: step.ID, Quantity: dto.Quantity, Date: date,
			Notes: strings.TrimSpace(dto.Notes)}
		stepLog.CreatedBy = actor.DisplayNameFrom(ctx)
		stepLog.ID = uuid.New()
		if err := tx.CreateStepLog(ctx, stepLog); err != nil {
			return apperrors.NewInternal(err, "Failed to record the process log")
		}
		stepSnapshot = *step
		if o.Status == domain.OrderReleased {
			o.Status = domain.OrderInProgress
			if err := tx.UpdateOrder(ctx, o); err != nil {
				return apperrors.NewInternal(err, "Failed to update production order")
			}
		}
		result = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	uc.postConversion(ctx, result, stepSnapshot, stepLog.ID, dto.Quantity, date)
	return uc.toOrderResponse(ctx, result), nil
}
