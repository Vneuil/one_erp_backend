package application

import (
	"context"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/google/uuid"
)

// purchaseOrderApprovalCallback implements approvalApp.DocumentStatusCallback
// for the "purchase_order" document type. It is registered with the
// approval module (see module.go) so that a Purchase Order approved or
// rejected from the generic Approval Center gets its status updated exactly
// the same way ApprovePurchaseOrder/RejectPurchaseOrder would do it -
// through the very same Finalize* methods, so there is exactly one place
// that mutates PO status.
type purchaseOrderApprovalCallback struct {
	uc ProcurementUseCase
}

// NewPurchaseOrderApprovalCallback is exported so module.go can construct
// it from a tenant-scoped ProcurementUseCase.
func NewPurchaseOrderApprovalCallback(uc ProcurementUseCase) approvalApp.DocumentStatusCallback {
	return &purchaseOrderApprovalCallback{uc: uc}
}

func (c *purchaseOrderApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseOrderApproved(ctx, documentID)
}

func (c *purchaseOrderApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseOrderRejected(ctx, documentID)
}

// PurchaseOrderDocumentType exposes purchaseOrderDocumentType for
// registration in module.go (RegisterCallbackFactory needs the exact
// string SubmitDocument used).
const PurchaseOrderDocumentType = purchaseOrderDocumentType

// purchaseRequestApprovalCallback implements approvalApp.DocumentStatusCallback
// for the "purchase_request" document type.
type purchaseRequestApprovalCallback struct {
	uc ProcurementUseCase
}

func NewPurchaseRequestApprovalCallback(uc ProcurementUseCase) approvalApp.DocumentStatusCallback {
	return &purchaseRequestApprovalCallback{uc: uc}
}

func (c *purchaseRequestApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseRequestApproved(ctx, documentID)
}

func (c *purchaseRequestApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseRequestRejected(ctx, documentID)
}

const PurchaseRequestDocumentType = purchaseRequestDocumentType

// purchaseInvoiceApprovalCallback implements DocumentStatusCallback (plus
// RejectWithReasonCallback) for "purchase_invoice".
type purchaseInvoiceApprovalCallback struct {
	uc ProcurementUseCase
}

func NewPurchaseInvoiceApprovalCallback(uc ProcurementUseCase) approvalApp.DocumentStatusCallback {
	return &purchaseInvoiceApprovalCallback{uc: uc}
}

func (c *purchaseInvoiceApprovalCallback) OnApproved(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseInvoiceApproved(ctx, documentID)
}

func (c *purchaseInvoiceApprovalCallback) OnRejected(ctx context.Context, documentID uuid.UUID) error {
	return c.uc.FinalizePurchaseInvoiceRejected(ctx, documentID, "")
}

func (c *purchaseInvoiceApprovalCallback) OnRejectedWithReason(ctx context.Context, documentID uuid.UUID, reason string, _ string) error {
	return c.uc.FinalizePurchaseInvoiceRejected(ctx, documentID, reason)
}

const PurchaseInvoiceDocumentType = purchaseInvoiceDocumentType
