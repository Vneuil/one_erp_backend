package http

import (
	"strconv"

	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// Extended Cash Vouchers (Draft/Update/Post/Delete)

func (h *Handler) UpdateCashVoucher(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in application.CashVoucherInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	v, err := uc.UpdateCashVoucher(h.ctx(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, "Voucher kas/bank berhasil diperbarui", v)
}

func (h *Handler) PostCashVoucher(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	v, err := uc.PostCashVoucher(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Voucher kas/bank berhasil diposting ke jurnal", v)
}

func (h *Handler) DeleteDraftCashVoucher(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteDraftCashVoucher(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Draft voucher berhasil dihapus", nil)
}

// Transfers

func (h *Handler) CreateTransfer(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in application.CashBankTransferInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	t, err := uc.CreateTransfer(h.ctx(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, "Transfer antar rekening berhasil dicatat", t)
}

func (h *Handler) PostTransfer(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	t, err := uc.PostTransfer(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Transfer antar rekening berhasil diposting", t)
}

func (h *Handler) VoidTransfer(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	t, err := uc.VoidTransfer(h.ctx(c), id, in.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Transfer antar rekening berhasil dibatalkan", t)
}

func (h *Handler) GetTransfer(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	t, err := uc.GetTransfer(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Data transfer berhasil dimuat", t)
}

func (h *Handler) ListTransfers(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	items, err := uc.ListTransfers(h.ctx(c), c.Query("status"), c.Query("from"), c.Query("to"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar transfer berhasil dimuat", items)
}

// Master Other Parties & Party Ledger

func (h *Handler) CreateOtherParty(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in application.OtherPartyInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	p, err := uc.CreateOtherParty(h.ctx(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, "Pihak lain berhasil dibuat", p)
}

func (h *Handler) UpdateOtherParty(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in application.OtherPartyInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	p, err := uc.UpdateOtherParty(h.ctx(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, "Pihak lain berhasil diperbarui", p)
}

func (h *Handler) ListOtherParties(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	items, err := uc.ListOtherParties(h.ctx(c), c.Query("search"), c.Query("category"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar pihak lain berhasil dimuat", items)
}

func (h *Handler) DeleteOtherParty(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteOtherParty(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Pihak lain berhasil dihapus", nil)
}

func (h *Handler) GetPartyLedger(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var partyID *uuid.UUID
	if raw := c.Query("partyId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid partyId format")
		}
		partyID = &parsed
	}
	out, err := uc.GetPartyLedger(h.ctx(c), c.Query("partyType"), partyID, c.Query("partyName"), c.Query("from"), c.Query("to"))
	if err != nil {
		return err
	}
	return response.OK(c, "Kartu pihak berhasil dimuat", out)
}

// Debit & Credit Notes

func (h *Handler) CreateNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in application.DebitCreditNoteInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	n, err := uc.CreateNote(h.ctx(c), in)
	if err != nil {
		return err
	}
	return response.Created(c, "Nota berhasil disimpan", n)
}

func (h *Handler) UpdateNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in application.DebitCreditNoteInput
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	n, err := uc.UpdateNote(h.ctx(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, "Nota berhasil diperbarui", n)
}

func (h *Handler) PostNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	n, err := uc.PostNote(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Nota berhasil diposting", n)
}

func (h *Handler) DeleteDraftNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteDraftNote(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Draft nota berhasil dihapus", nil)
}

func (h *Handler) VoidNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	n, err := uc.VoidNote(h.ctx(c), id, in.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Nota berhasil dibatalkan", n)
}

func (h *Handler) GetNote(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	n, err := uc.GetNote(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Data nota berhasil dimuat", n)
}

func (h *Handler) ListNotes(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	items, err := uc.ListNotes(h.ctx(c), domain.NoteFilter{
		Type:      c.Query("type"),
		Status:    c.Query("status"),
		PartyType: c.Query("partyType"),
		From:      c.Query("from"),
		To:        c.Query("to"),
	})
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar nota berhasil dimuat", items)
}

// Accounting Periods (Tutup Buku)

func (h *Handler) ListPeriods(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	year, _ := strconv.Atoi(c.Query("year"))
	items, err := uc.ListPeriods(h.ctx(c), year)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar periode akuntansi berhasil dimuat", items)
}

func (h *Handler) ActivateCutoff(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in struct {
		Period string `json:"period"`
	}
	_ = c.BodyParser(&in)
	p, err := uc.ActivateCutoff(h.ctx(c), in.Period)
	if err != nil {
		return err
	}
	return response.OK(c, "Periode cut-off berhasil diaktifkan", p)
}

func (h *Handler) GetPeriodChecklist(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	chk, err := uc.GetPeriodChecklist(h.ctx(c), c.Params("period"))
	if err != nil {
		return err
	}
	return response.OK(c, "Checklist tutup buku berhasil dimuat", chk)
}

func (h *Handler) ClosePeriod(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in struct {
		CloseFiscalYear *bool `json:"closeFiscalYear"`
	}
	_ = c.BodyParser(&in)
	closeYear := true
	if in.CloseFiscalYear != nil {
		closeYear = *in.CloseFiscalYear
	}
	p, err := uc.ClosePeriod(h.ctx(c), c.Params("period"), closeYear)
	if err != nil {
		return err
	}
	return response.OK(c, "Periode berhasil ditutup (Tutup Buku)", p)
}

func (h *Handler) ReopenPeriod(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	p, err := uc.ReopenPeriod(h.ctx(c), c.Params("period"), in.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Periode berhasil dibuka kembali", p)
}

func (h *Handler) ListPeriodLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	logs, err := uc.ListPeriodLogs(h.ctx(c), c.Params("period"))
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat periode berhasil dimuat", logs)
}
