package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	sales := router.Group("/sales", protected, tenantCtx)

	sales.Post("/orders/upload-attachment", h.UploadAttachment)
	sales.Get("/orders/attachment/download", h.DownloadAttachmentByKey)
	sales.Get("/orders/:id/attachment", h.DownloadAttachment)
	sales.Put("/orders/:id/invoice-document", h.AttachInvoiceDocument)
	sales.Get("/orders/:id/invoice-attachment", h.DownloadInvoiceAttachment)
	sales.Get("/orders/last-price", h.GetLastSalePrice)
	sales.Post("/orders", h.CreateOrder)
	sales.Get("/orders", h.ListOrders)
	sales.Get("/orders/:id", h.GetOrderByID)
	sales.Put("/orders/:id", h.UpdateOrder)
	sales.Delete("/orders/:id", h.DeleteOrder)
	sales.Get("/orders/:id/revisions", h.ListOrderRevisions)
	sales.Post("/orders/:id/submit", h.SubmitOrder)
	sales.Post("/orders/:id/approve", h.ApproveOrder)
	sales.Post("/orders/:id/reject", h.RejectOrder)
	sales.Get("/orders/:id/billing-schedule", h.ListBillingSchedule)
	sales.Put("/orders/:id/billing-schedule", h.SetBillingSchedule)
	sales.Post("/billing-terms/:id/invoice", h.InvoiceBillingTerm)

	sales.Post("/quotations", h.CreateQuotation)
	sales.Get("/quotations", h.ListQuotations)
	sales.Get("/quotations/:id", h.GetQuotationByID)
	sales.Put("/quotations/:id", h.UpdateQuotation)
	sales.Post("/quotations/:id/cancel", h.CancelQuotation)
	sales.Post("/quotations/:id/convert", h.ConvertQuotationToOrder)

	// Customer POs (PO Masuk dari Pelanggan)
	sales.Post("/customer-pos", h.CreateCustomerPO)
	sales.Get("/customer-pos", h.ListCustomerPOs)
	sales.Get("/customer-pos/:id", h.GetCustomerPOByID)
	sales.Put("/customer-pos/:id", h.UpdateCustomerPO)
	sales.Delete("/customer-pos/:id", h.DeleteCustomerPO)
	sales.Post("/customer-pos/:id/submit", h.SubmitCustomerPO)
	sales.Post("/customer-pos/:id/approve", h.ApproveCustomerPO)
	sales.Post("/customer-pos/:id/reject", h.RejectCustomerPO)
	sales.Post("/customer-pos/:id/agree", h.AgreeCustomerPO)
	sales.Post("/customer-pos/:id/negotiate", h.NegotiateCustomerPO)
	sales.Post("/customer-pos/:id/cancel", h.CancelCustomerPO)

	// PI / CI menu: governed dynamically by rbac.Enforce ("trade-invoices" module).
	trade := sales.Group("/trade-invoices")
	trade.Post("/", h.CreateTradeInvoice)
	trade.Get("/", h.ListTradeInvoices)
	trade.Get("/:id", h.GetTradeInvoice)
	trade.Put("/:id", h.UpdateTradeInvoice)
	trade.Delete("/:id", h.DeleteTradeInvoice)
	trade.Post("/:id/issue", h.IssueTradeInvoice)
	trade.Post("/:id/cancel", h.CancelTradeInvoice)
	trade.Post("/:id/create-order", h.CreateOrderFromTradeInvoice)

	// Packing List (PL) menu: governed dynamically by rbac.Enforce ("packing-lists" module).
	pl := sales.Group("/packing-lists")
	pl.Post("/", h.CreatePackingList)
	pl.Get("/", h.ListPackingLists)
	pl.Get("/:id", h.GetPackingList)
	pl.Put("/:id", h.UpdatePackingList)
	pl.Post("/:id/issue", h.IssuePackingList)
	pl.Post("/:id/cancel", h.CancelPackingList)
	pl.Delete("/:id", h.DeletePackingList)

	sales.Post("/invoices", h.CreateInvoice)
	sales.Get("/invoices", h.ListInvoices)
	sales.Get("/invoices/:id", h.GetInvoiceByID)
	sales.Get("/invoices/:id/print-package", h.GetInvoicePrintPackage)
	sales.Put("/invoices/:id", h.UpdateInvoice)
	sales.Post("/invoices/:id/submit", h.SubmitInvoice)
	sales.Post("/invoices/:id/approve", h.ApproveInvoice)
	sales.Post("/invoices/:id/reject", h.RejectInvoice)
	sales.Post("/invoices/:id/payments", h.RecordInvoicePayment)
	sales.Get("/invoices/:id/payments", h.ListInvoicePayments)
	sales.Post("/invoices/:id/payments/:voucherId/cancel", h.CancelInvoicePayment)

	sales.Post("/deliveries", h.CreateDelivery)
	sales.Get("/deliveries", h.ListDeliveries)
	sales.Put("/deliveries/:id/shipping-cost", h.RecordShippingCost)

	sales.Post("/down-payments", h.CreateDownPayment)
	sales.Get("/down-payments", h.ListDownPayments)
	sales.Post("/down-payments/:id/apply", h.ApplyDownPayment)

	sales.Post("/returns", h.CreateSalesReturn)
	sales.Get("/returns", h.ListSalesReturns)
	sales.Get("/returns/:id", h.GetSalesReturnByID)
}
