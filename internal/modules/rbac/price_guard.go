package rbac

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
)

// The "Harga" permission. Modules listed here hide money from roles that lack
// it: amounts in responses are zeroed and writes carrying amounts are refused.
// Keep in step with PRICE_MODULES in the frontend (lib/price-modules.ts).
var priceModules = map[string]bool{
	"sales": true, "trade-invoices": true, "procurement": true, "product": true,
	"inventory": true, "manufacturing": true, "bom": true, "qc": true,
	"shipping-methods": true, "pos": true, "crm": true, "project": true,
	"contracts": true, "commission": true, "assets": true, "finance": true,
	"banking": true, "payroll": true, "hrm": true, "report": true,
}

var moneyKeys = keySet(`
acquisitionCost actualCost additionalCost allocatedBudget allowance allowanceBbm
allowanceFlexible allowanceKos allowancePosition allowancePositionBase allowances
amount amountFc amountIdr amountTendered appliedAmount appliedUnitRate availableLimit
avgOrderValue avgPrice avgWonValue balance balanceAfter balanceAmount balanceFc
balanceIdr bankFeeIdr baseAmount baseSalary baseTotal bbmMonthlySalesDailyRate
bbmWeeklyDailyRate bonusAmount bonusShipment bonusTeladan bookValue bookValueDifference
brontolTotal calculatedCommissionAmount changeAmount closingBalance closingBalanceFc
closingCredit closingDebit commercialBookValue commissionRate contractValue cost
costAmount costApplied costOfGoodsSold costPrice costReturned crAmount credit
creditFc creditLimit creditableVatAmount creditedAmount currentBalance currentBalanceFc
currentBookValue currentValue debit debitFc deductionAbsence deductionAdvance
deductionCanteen deductionCoop deductionLate deductionPositionAllowance deductionTax
deductions disburseAmount discount discountAmount discounts dpAmount dppOtherValue
earnedRevenue estimatedAmount estimatedValue fiscalBookValue forecastProfit
forecastMarginPct freightCost fromAmountFc fromAmountIdr grossProfit hourlyRate
initialBalance issuedValue itemPrice itemsRevenue item_price kbsAmount laborRatePerHour
laborValue ledgerBalance lostValue marginPct materialCostPerUnit materialValue
maxAmount minAmount model_discounted_price monthlyDeduction mutationCredit
mutationDebit netProfit newBuyerRate20Ft newBuyerRate40Ft newBuyerRateLcl
newResidualValue newResidualValueBasis oldResidualValue oldResidualValueBasis
openValue openingBalance openingBalanceFc openingCredit openingDebit originalAmount
overdueTotal overheadRatePerHour overheadValue overtimePay paidAmount payment
pjBalanceAmount pjTotalRealized plannedCost plannedMargin plannedMarginPct price
pricePerMonth profitToDate projectedMargin purchasePrice rabValue rapValue
refundedAmount remainingAmount remainingBalance residualValue residualValueBasis
residualValueSnapshot returnedAmount revenue roundingAmount runningBalance salary
salePrice sale_price salesOrderAmount salesRevenueThisMonth sellingPrice
settledInvoiceAmount shipmentRate shipmentRate20Ft shipmentRate40Ft shipmentRateLcl
shippingCost spentTotal subtotal takeHomePay tax taxAmount taxBase
teladanAnnualBonus teladanQuarterlyBonus teladanSemesterBonus toAmountFc toAmountIdr
total totalAccumulated totalAmount totalBalance totalBonusAmount totalBookValue
totalBookValueDifference totalCharges totalClosingCredit totalClosingDebit
totalClosingIdr totalCommercialAccumulated totalCommercialBookValue
totalCommercialPeriod totalCommission totalCost totalCredit totalCreditFc totalDebit
totalDebitFc totalDeductions totalExpenses totalFiscalAccumulated totalFiscalBookValue
totalFiscalPeriod totalIn totalInFc totalInIdr totalIncome totalInventoryValue
totalInvoice totalInvoiced totalLaborValue totalLiabilitiesAndEquity totalLoan
totalMaterialValue totalMutationCredit totalMutationDebit totalOpeningCredit
totalOpeningDebit totalOpeningIdr totalOut totalOutFc totalOutIdr totalOverheadValue
totalPaid totalPayments totalPeriodDifference totalPostedInPeriod totalPrice
totalReceived totalResidualValue totalRevenue totalSpentThisMonth totalValue
totalWipValue totalFc total_amount unitCost unitPrice untrackedValue value
vatAmount vatCreditable vatOtherValueBase weeklyDailyRate weightedValue wipValue
wonValue`)

// moneyGroups are objects or lists whose every number is money.
var moneyGroups = keySet(`bucketTotals bucketValues revenueByChannel revenueByStatus totals totalsByCurrency`)

func keySet(s string) map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(s) {
		m[k] = true
	}
	return m
}

// productPriceViewers lets document forms read the product master price they
// need when the caller holds Harga on the document's own module.
var productPriceViewers = map[string][]string{
	"sellingPrice": {"sales", "pos", "trade-invoices"},
	"costPrice":    {"procurement", "inventory", "manufacturing", "bom", "finance"},
}

// hasHarga reports whether the merged permissions grant Harga on module.
func hasHarga(perms map[string]actor.ModulePermission, module string) bool {
	p := perms[module]
	return p.CanViewPrices || p.CanEditPrices
}

// selfPreserving matches the create/update routes whose use case keeps stored
// prices when the caller lacks Harga. Other routes under them are still guarded.
var selfPreserving = regexp.MustCompile(`^/api/v1/(sales/orders|procurement/requests)(/[0-9a-fA-F-]{36})?/?$`)

// priceExempt are reference data and self-service routes that stay usable.
func priceExempt(method, path string) bool {
	if strings.HasPrefix(path, "/api/v1/currencies") || strings.HasPrefix(path, "/api/v1/exchange-rates") {
		return true
	}
	// Condition checks post a sensor reading named "value".
	if strings.HasPrefix(path, "/api/v1/manufacturing/") && strings.Contains(path, "evaluate") {
		return true
	}
	// Employees file their own claims and loans.
	clean := strings.TrimRight(path, "/")
	return method == fiber.MethodPost && (clean == "/api/v1/reimbursements" || clean == "/api/v1/cooperative/loans")
}

// guardPrices runs the handler for a caller without Harga on module.
func guardPrices(c *fiber.Ctx, module, email string, perms map[string]actor.ModulePermission) error {
	path, method := c.Path(), c.Method()
	// QC is mostly lab readings; only the brontol report carries money.
	if module == "qc" && !strings.HasPrefix(path, "/api/v1/qc/brontol") {
		return c.Next()
	}
	if !priceModules[module] || hasHarga(perms, module) || priceExempt(method, path) {
		return c.Next()
	}

	write := method == fiber.MethodPost || method == fiber.MethodPut || method == fiber.MethodPatch
	if write && !selfPreserving.MatchString(path) {
		if body, ok := decodeJSON(c.Body()); ok {
			if module == "product" {
				// Update DTOs use pointers, so dropping the key keeps the stored price.
				if method != fiber.MethodPost && dropMoney(body) {
					if raw, err := json.Marshal(body); err == nil {
						c.Request().SetBody(raw)
					}
				}
			} else if carriesMoney(body, method != fiber.MethodPost) {
				return errors.NewForbidden("Role Anda tidak punya akses Harga pada modul ini, sehingga data berisi nominal tidak bisa disimpan")
			}
		}
	}

	if err := c.Next(); err != nil {
		return err
	}
	if !strings.HasPrefix(string(c.Response().Header.ContentType()), fiber.MIMEApplicationJSON) {
		return nil
	}
	body, ok := decodeJSON(c.Response().Body())
	if !ok {
		return nil
	}
	keep := quantityKeys(module, path)
	if module == "product" && method == fiber.MethodGet {
		for key, viewers := range productPriceViewers {
			for _, m := range viewers {
				if hasHarga(perms, m) {
					keep[key] = true
				}
			}
		}
	}
	raw, err := json.Marshal(maskMoney(body, keep, email, false))
	if err != nil {
		return errors.NewInternal(err, "Unable to hide prices")
	}
	c.Set("X-Prices-Hidden", "1")
	c.Response().SetBodyRaw(raw)
	return nil
}

// quantityKeys are money-like names that mean a count on some routes.
func quantityKeys(module, path string) map[string]bool {
	switch {
	case module == "inventory" || strings.Contains(path, "stock"):
		return map[string]bool{"balance": true, "total": true}
	case module == "hrm":
		return map[string]bool{"total": true}
	}
	return map[string]bool{}
}

func decodeJSON(raw []byte) (any, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func isNumeric(v any) (nonZero, ok bool) {
	var s string
	switch n := v.(type) {
	case json.Number:
		s = n.String()
	case string:
		s = n
	default:
		return false, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f != 0, err == nil
}

// maskMoney zeroes money values. A record the caller requested themselves
// (requesterEmail) keeps its figures.
func maskMoney(v any, keep map[string]bool, email string, inGroup bool) any {
	switch t := v.(type) {
	case []any:
		for i := range t {
			t[i] = maskMoney(t[i], keep, email, inGroup)
		}
	case map[string]any:
		if own, _ := t["requesterEmail"].(string); email != "" && strings.EqualFold(own, email) {
			return t
		}
		for k, child := range t {
			if k == "meta" || keep[k] {
				continue
			}
			if k == "sayTotalText" {
				t[k] = ""
				continue
			}
			if _, ok := isNumeric(child); ok {
				if inGroup || moneyKeys[k] {
					if _, isText := child.(string); isText {
						t[k] = "0"
					} else {
						t[k] = json.Number("0")
					}
				}
				continue
			}
			t[k] = maskMoney(child, keep, email, inGroup || moneyGroups[k])
		}
	case json.Number:
		if inGroup {
			return json.Number("0")
		}
	}
	return v
}

// carriesMoney reports whether a request body sets an amount. On updates a zero
// counts too: it usually is a masked value being saved back over the real one.
func carriesMoney(v any, zeroCounts bool) bool {
	switch t := v.(type) {
	case []any:
		for _, child := range t {
			if carriesMoney(child, zeroCounts) {
				return true
			}
		}
	case map[string]any:
		for k, child := range t {
			if nonZero, ok := isNumeric(child); ok {
				if moneyKeys[k] && (nonZero || zeroCounts) {
					return true
				}
				continue
			}
			if carriesMoney(child, zeroCounts) {
				return true
			}
		}
	}
	return false
}

// dropMoney removes amount keys, reporting whether any were present.
func dropMoney(v any) bool {
	dropped := false
	switch t := v.(type) {
	case []any:
		for _, child := range t {
			dropped = dropMoney(child) || dropped
		}
	case map[string]any:
		for k, child := range t {
			if moneyKeys[k] {
				delete(t, k)
				dropped = true
				continue
			}
			dropped = dropMoney(child) || dropped
		}
	}
	return dropped
}
