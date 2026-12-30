package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	procurement := router.Group("/procurement", protected, tenantCtx)

	requests := procurement.Group("/requests")
	requests.Post("/", h.CreatePurchaseRequest)
	requests.Get("/", h.ListPurchaseRequests)
	requests.Get("/last-price", h.GetLastPurchasePrice)
	requests.Get("/:id", h.GetPurchaseRequestByID)
	requests.Put("/:id", h.UpdatePurchaseRequest)
	requests.Delete("/:id", h.DeletePurchaseRequest)
	requests.Post("/:id/submit", h.SubmitPurchaseRequest)
	requests.Post("/:id/approve", h.ApprovePurchaseRequest)
	requests.Post("/:id/reject", h.RejectPurchaseRequest)

	orders := procurement.Group("/orders")
	orders.Post("/", h.CreatePurchaseOrder)
	orders.Get("/", h.ListPurchaseOrders)
	orders.Get("/last-price", h.GetLastPOPrice)
	orders.Get("/:id", h.GetPurchaseOrderByID)
	orders.Put("/:id", h.UpdatePurchaseOrder)
	orders.Delete("/:id", h.DeletePurchaseOrder)
	orders.Put("/:id/supplier-ref", h.SetPurchaseOrderSupplierRef)
	orders.Post("/:id/submit", h.SubmitPurchaseOrder)
	orders.Post("/:id/approve", h.ApprovePurchaseOrder)
	orders.Post("/:id/reject", h.RejectPurchaseOrder)
	orders.Post("/:id/cancel", h.CancelPurchaseOrder)

	unitSizes := procurement.Group("/supplier-unit-sizes")
	unitSizes.Get("/", h.ListSupplierUnitSizes)
	unitSizes.Put("/", h.SaveSupplierUnitSize)
	unitSizes.Delete("/", h.DeleteSupplierUnitSize)

	receipts := procurement.Group("/receipts")
	receipts.Post("/", h.CreateGoodsReceipt)
	receipts.Get("/", h.ListGoodsReceipts)
	receipts.Get("/:id", h.GetGoodsReceiptByID)
	receipts.Put("/:id", h.UpdateGoodsReceipt)
	receipts.Post("/:id/bag-entries", h.GenerateBagEntries)
	receipts.Put("/:id/bag-entries", h.SaveBagEntries)
	receipts.Post("/:id/confirm", h.ConfirmGoodsReceipt)

	invoices := procurement.Group("/invoices")
	invoices.Post("/", h.CreatePurchaseInvoice)
	invoices.Get("/", h.ListPurchaseInvoices)
	invoices.Get("/:id", h.GetPurchaseInvoiceByID)
	invoices.Put("/:id", h.UpdatePurchaseInvoice)
	invoices.Delete("/:id", h.DeletePurchaseInvoice)
	invoices.Post("/:id/submit", h.SubmitPurchaseInvoice)
	invoices.Post("/:id/approve", h.ApprovePurchaseInvoice)
	invoices.Post("/:id/reject", h.RejectPurchaseInvoice)
	invoices.Post("/:id/payments", h.RecordInvoicePayment)
	invoices.Get("/:id/payments", h.ListInvoicePayments)
	invoices.Post("/:id/payments/:voucherId/cancel", h.CancelInvoicePayment)

	downPayments := procurement.Group("/down-payments")
	downPayments.Post("/", h.CreateDownPayment)
	downPayments.Get("/", h.ListDownPayments)

	returns := procurement.Group("/returns")
	returns.Post("/", h.CreatePurchaseReturn)
	returns.Get("/", h.ListPurchaseReturns)
	returns.Get("/:id", h.GetPurchaseReturnByID)

	invoiceReceipts := procurement.Group("/invoice-receipts")
	invoiceReceipts.Post("/", h.CreateInvoiceReceipt)
	invoiceReceipts.Get("/", h.ListInvoiceReceipts)
	invoiceReceipts.Get("/:id", h.GetInvoiceReceiptByID)

	docs := procurement.Group("/documents")
	docs.Post("/:entityType/:entityId", h.UploadDocuments)
	docs.Get("/:entityType/:entityId", h.ListDocuments)
	docs.Get("/item/:docId/download", h.DownloadDocument)
	docs.Delete("/item/:docId", h.DeleteDocument)
}
