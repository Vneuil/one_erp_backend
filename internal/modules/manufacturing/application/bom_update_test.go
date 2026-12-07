package application

import (
	"context"
	"testing"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

func TestUpdateBOMFullAndPartial(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	newName := "Kemeja Premium Recipe"
	newVer := "v2.0"
	inactive := false
	newLines := []BOMLineDTO{
		{ComponentProductID: f.rm1, QuantityRequired: 3, Unit: "m"},
	}
	newProcs := []BOMProcessDTO{
		{Name: "Cutting", StandardMinutes: 10, LaborRatePerHour: 12000, OverheadRatePerHour: 6000, RequiresQCPass: true, QCProcessCode: "qc-01"},
		{Name: "Packing", StandardMinutes: 5},
	}

	updated, err := f.uc.UpdateBOM(ctx, f.bom.ID, UpdateBOMDTO{
		ProductID: &f.fg,
		Name:      &newName,
		Version:   &newVer,
		IsActive:  &inactive,
		Lines:     &newLines,
		Processes: &newProcs,
	})
	if err != nil {
		t.Fatalf("UpdateBOM failed: %v", err)
	}
	if updated.Name != newName || updated.Version != newVer || updated.IsActive {
		t.Fatalf("unexpected header after UpdateBOM: %+v", updated)
	}
	if len(updated.Lines) != 1 || updated.Lines[0].QuantityRequired != 3 || updated.Lines[0].Unit != "m" {
		t.Fatalf("unexpected lines after UpdateBOM: %+v", updated.Lines)
	}
	if len(updated.Processes) != 2 || updated.Processes[0].Sequence != 1 || updated.Processes[1].Sequence != 2 {
		t.Fatalf("unexpected processes sequence after UpdateBOM: %+v", updated.Processes)
	}
	if !updated.Processes[0].RequiresQCPass || updated.Processes[0].QCProcessCode != "QC-01" {
		t.Fatalf("expected QC gate fields preserved/uppercased, got %+v", updated.Processes[0])
	}

	// Partial update (Lines and Processes omitted) preserves existing lines and processes.
	rev := "v2.1"
	active := true
	partial, err := f.uc.UpdateBOM(ctx, f.bom.ID, UpdateBOMDTO{
		Version:  &rev,
		IsActive: &active,
	})
	if err != nil {
		t.Fatalf("partial UpdateBOM failed: %v", err)
	}
	if partial.Version != "v2.1" || !partial.IsActive {
		t.Fatalf("unexpected partial header: %+v", partial)
	}
	if len(partial.Lines) != 1 || len(partial.Processes) != 2 {
		t.Fatalf("expected existing lines/processes preserved, got lines=%d procs=%d", len(partial.Lines), len(partial.Processes))
	}
}

func TestUpdateBOMValidationErrors(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	// Not found -> 404
	if _, err := f.uc.UpdateBOM(ctx, uuid.New(), UpdateBOMDTO{}); err == nil {
		t.Fatal("expected error for missing BOM")
	} else if ae, ok := err.(*apperrors.AppError); !ok || ae.StatusCode != 404 {
		t.Fatalf("expected 404, got %v", err)
	}

	// Empty lines slice -> 400
	emptyLines := []BOMLineDTO{}
	if _, err := f.uc.UpdateBOM(ctx, f.bom.ID, UpdateBOMDTO{Lines: &emptyLines}); err == nil {
		t.Fatal("expected error for empty lines")
	}

	// Non-positive quantity -> 400
	badLines := []BOMLineDTO{{ComponentProductID: f.rm1, QuantityRequired: 0}}
	if _, err := f.uc.UpdateBOM(ctx, f.bom.ID, UpdateBOMDTO{Lines: &badLines}); err == nil {
		t.Fatal("expected error for zero quantity")
	}

	// Rate without standard minutes -> 400
	badProcs := []BOMProcessDTO{{Name: "Potong", StandardMinutes: 0, LaborRatePerHour: 10000}}
	if _, err := f.uc.UpdateBOM(ctx, f.bom.ID, UpdateBOMDTO{Processes: &badProcs}); err == nil {
		t.Fatal("expected error when labor rate has no standardMinutes")
	}
}
