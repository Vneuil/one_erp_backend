package domain

import (
	"errors"
	"math"
	"strings"
)

// PaymentTermStep is one instalment of a staged Term of Payment (e.g. 30-30-40).
type PaymentTermStep struct {
	Label   string  `json:"label"`
	Percent float64 `json:"percent"`
	DueDate string  `json:"dueDate,omitempty"`
}

const maxPaymentSteps = 12

// NormalizePaymentSchedule trims labels and validates a staged payment plan. An
// empty plan is valid and means the PO follows its single payment term.
func NormalizePaymentSchedule(steps []PaymentTermStep) ([]PaymentTermStep, error) {
	if len(steps) == 0 {
		return []PaymentTermStep{}, nil
	}
	if len(steps) < 2 || len(steps) > maxPaymentSteps {
		return nil, errors.New("Termin bertahap harus 2 sampai 12 tahap")
	}
	out := make([]PaymentTermStep, len(steps))
	total := 0.0
	for i, step := range steps {
		step.Label = strings.TrimSpace(step.Label)
		if step.Label == "" {
			return nil, errors.New("Setiap tahap termin wajib punya nama")
		}
		if step.Percent <= 0 {
			return nil, errors.New("Persentase setiap tahap termin harus lebih dari 0")
		}
		total += step.Percent
		out[i] = step
	}
	if math.Abs(total-100) > 0.01 {
		return nil, errors.New("Total persentase termin harus 100%")
	}
	return out, nil
}
