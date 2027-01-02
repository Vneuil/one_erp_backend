package audit

import (
	"fmt"
	"strings"
)

// ParentSpec defines how a child/line-item table links back to its parent document table.
type ParentSpec struct {
	ParentTable string
	FKColumns   []string
}

var parentRegistry = map[string]ParentSpec{
	// Sales & Customer
	"sales_order_lines":        {ParentTable: "sales_orders", FKColumns: []string{"sales_order_id", "order_id"}},
	"quotation_lines":          {ParentTable: "quotations", FKColumns: []string{"quotation_id"}},
	"customer_po_lines":        {ParentTable: "customer_pos", FKColumns: []string{"customer_po_id"}},
	"sales_delivery_lines":     {ParentTable: "sales_deliveries", FKColumns: []string{"delivery_id", "sales_delivery_id"}},
	"sales_return_lines":       {ParentTable: "sales_returns", FKColumns: []string{"return_id", "sales_return_id"}},
	"sales_packing_list_lines": {ParentTable: "sales_packing_lists", FKColumns: []string{"packing_list_id"}},
	"sales_trade_invoice_lines": {ParentTable: "sales_trade_invoices", FKColumns: []string{"trade_invoice_id"}},
	"customer_addresses":       {ParentTable: "customers", FKColumns: []string{"customer_id"}},

	// Procurement, Inventory & Warehouse
	"procurement_purchase_request_lines":    {ParentTable: "procurement_purchase_requests", FKColumns: []string{"purchase_request_id", "request_id"}},
	"procurement_purchase_order_lines":      {ParentTable: "procurement_purchase_orders", FKColumns: []string{"purchase_order_id", "order_id"}},
	"procurement_goods_receipt_lines":       {ParentTable: "procurement_goods_receipts", FKColumns: []string{"goods_receipt_id", "receipt_id"}},
	"procurement_goods_receipt_bag_entries": {ParentTable: "procurement_goods_receipts", FKColumns: []string{"goods_receipt_id", "receipt_id"}},
	"procurement_purchase_return_lines":     {ParentTable: "procurement_purchase_returns", FKColumns: []string{"purchase_return_id", "return_id"}},
	"procurement_invoice_receipt_lines":     {ParentTable: "procurement_invoice_receipts", FKColumns: []string{"invoice_receipt_id", "receipt_id"}},
	"inventory_stock_opname_lines":          {ParentTable: "inventory_stock_opnames", FKColumns: []string{"opname_id", "stock_opname_id"}},
	"inventory_stock_document_lines":        {ParentTable: "inventory_stock_documents", FKColumns: []string{"document_id", "stock_document_id"}},
	"inventory_raw_material_stock_logs":     {ParentTable: "inventory_raw_material_stock_entries", FKColumns: []string{"entry_id", "stock_entry_id"}},
	"warehouse_pick_wave_lines":             {ParentTable: "warehouse_pick_waves", FKColumns: []string{"pick_wave_id", "wave_id"}},

	// Manufacturing & QC
	"manufacturing_bom_lines":                     {ParentTable: "manufacturing_boms", FKColumns: []string{"bom_id"}},
	"manufacturing_bom_processes":                 {ParentTable: "manufacturing_boms", FKColumns: []string{"bom_id"}},
	"manufacturing_production_steps":              {ParentTable: "manufacturing_production_orders", FKColumns: []string{"production_order_id", "order_id"}},
	"manufacturing_production_step_logs":          {ParentTable: "manufacturing_production_orders", FKColumns: []string{"production_order_id", "order_id"}},
	"manufacturing_material_requisition_lines":    {ParentTable: "manufacturing_material_requisitions", FKColumns: []string{"requisition_id", "material_requisition_id"}},
	"manufacturing_liquid_sugar_dispensing":       {ParentTable: "manufacturing_material_requisitions", FKColumns: []string{"requisition_id", "material_requisition_id"}},
	"manufacturing_oven_cycle_lines":              {ParentTable: "manufacturing_oven_logs", FKColumns: []string{"oven_log_id", "oven_id"}},
	"manufacturing_raw_material_request_bag_entries": {ParentTable: "manufacturing_raw_material_request_reports", FKColumns: []string{"report_id", "request_report_id"}},
	"manufacturing_production_output_report_items":   {ParentTable: "manufacturing_production_output_reports", FKColumns: []string{"report_id", "output_report_id"}},
	"qc_coa_parameter_lines":                      {ParentTable: "qc_certificates_of_analysis", FKColumns: []string{"coa_id", "certificate_id"}},
	"qc_inspection_items":                         {ParentTable: "qc_inspections", FKColumns: []string{"inspection_id"}},
	"qc_packaging_label_check_items":              {ParentTable: "qc_packaging_label_checks", FKColumns: []string{"check_id", "label_check_id"}},

	// Finance, Tax, Banking & Assets
	"finance_journal_lines":             {ParentTable: "finance_journal_entries", FKColumns: []string{"journal_entry_id", "entry_id"}},
	"finance_cash_voucher_lines":        {ParentTable: "finance_cash_vouchers", FKColumns: []string{"voucher_id", "cash_voucher_id"}},
	"finance_temp_advance_lines":        {ParentTable: "finance_temp_advances", FKColumns: []string{"temp_advance_id", "advance_id"}},
	"finance_cash_advance_plan_lines":   {ParentTable: "finance_cash_advances", FKColumns: []string{"cash_advance_id", "advance_id"}},
	"finance_cash_advance_settlement_lines": {ParentTable: "finance_cash_advances", FKColumns: []string{"cash_advance_id", "advance_id"}},
	"finance_note_lines":                {ParentTable: "finance_notes", FKColumns: []string{"note_id"}},
	"finance_petty_cash_transactions":   {ParentTable: "finance_petty_cash_funds", FKColumns: []string{"fund_id", "petty_cash_fund_id"}},
	"finance_period_logs":               {ParentTable: "finance_accounting_periods", FKColumns: []string{"period_id", "accounting_period_id"}},
	"tax_invoice_lines":                 {ParentTable: "tax_invoices", FKColumns: []string{"tax_invoice_id", "invoice_id"}},
	"banking_bank_statement_lines":      {ParentTable: "banking_bank_accounts", FKColumns: []string{"bank_account_id", "account_id"}},
	"assets_depreciation_books":         {ParentTable: "assets_fixed_assets", FKColumns: []string{"asset_id", "fixed_asset_id"}},
	"assets_depreciation_postings":      {ParentTable: "assets_fixed_assets", FKColumns: []string{"asset_id", "fixed_asset_id"}},
	"assets_reassessments":              {ParentTable: "assets_fixed_assets", FKColumns: []string{"asset_id", "fixed_asset_id"}},

	// HRM, Payroll, Project, POS, Tools, Public & RBAC
	"employee_certificates":      {ParentTable: "employees", FKColumns: []string{"employee_id"}},
	"kpi_evaluation_items":       {ParentTable: "kpi_evaluations", FKColumns: []string{"evaluation_id", "kpi_evaluation_id"}},
	"training_participants":      {ParentTable: "training_schedules", FKColumns: []string{"schedule_id", "training_schedule_id"}},
	"training_evaluations":       {ParentTable: "training_schedules", FKColumns: []string{"schedule_id", "training_schedule_id"}},
	"hrletters_recipients":       {ParentTable: "hrletters_letters", FKColumns: []string{"letter_id"}},
	"payroll_entries":            {ParentTable: "payroll_policies", FKColumns: []string{"policy_id", "payroll_policy_id"}},
	"pos_transaction_lines":      {ParentTable: "pos_transactions", FKColumns: []string{"transaction_id", "pos_transaction_id"}},
	"pos_refunds":                {ParentTable: "pos_transactions", FKColumns: []string{"transaction_id", "pos_transaction_id"}},
	"project_time_entries":       {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"project_budget_items":       {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"project_cost_entries":       {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"project_work_orders":        {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"project_tasks":              {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"task_checklist_items":       {ParentTable: "project_tasks", FKColumns: []string{"task_id", "project_task_id"}},
	"project_tickets":            {ParentTable: "projects", FKColumns: []string{"project_id"}},
	"goal_check_ins":             {ParentTable: "goal_goals", FKColumns: []string{"goal_id"}},
	"support_ticket_replies":     {ParentTable: "support_tickets", FKColumns: []string{"ticket_id"}},
	"docflow_form_responses":     {ParentTable: "docflow_forms", FKColumns: []string{"form_id"}},
	"docflow_signature_requests": {ParentTable: "docflow_signature_documents", FKColumns: []string{"document_id", "signature_document_id"}},
	"docflow_meeting_notes":      {ParentTable: "docflow_meetings", FKColumns: []string{"meeting_id"}},
	"collaboration_messages":     {ParentTable: "collaboration_conversations", FKColumns: []string{"conversation_id"}},
	"omnichannel_messages":       {ParentTable: "omnichannel_conversations", FKColumns: []string{"conversation_id"}},
	"guestbook_entries":          {ParentTable: "guestbook_books", FKColumns: []string{"book_id"}},
	"guesthygiene_entries":       {ParentTable: "guesthygiene_forms", FKColumns: []string{"form_id"}},
	"role_permissions":           {ParentTable: "roles", FKColumns: []string{"role_id"}},
	"user_roles":                 {ParentTable: "users", FKColumns: []string{"user_id"}},
	"approval_workflow_levels":   {ParentTable: "approval_workflows", FKColumns: []string{"workflow_id"}},
	"approval_steps":             {ParentTable: "approval_requests", FKColumns: []string{"request_id"}},
}

func cleanTableName(table string) string {
	clean := strings.ToLower(strings.TrimSpace(table))
	if idx := strings.LastIndex(clean, "."); idx >= 0 {
		clean = clean[idx+1:]
	}
	return strings.Trim(clean, `"`)
}

// ResolveParent returns the parent table name and parent record ID for a row
// belonging to a registered child/line-item table, or empty strings if none match.
func ResolveParent(table string, row map[string]any) (parentTable, parentID string) {
	if len(row) == 0 {
		return "", ""
	}
	spec, ok := parentRegistry[cleanTableName(table)]
	if !ok {
		return "", ""
	}
	for _, fk := range spec.FKColumns {
		v, exists := row[fk]
		if !exists || isEmptyValue(v) {
			continue
		}
		id := strings.TrimSpace(fmt.Sprintf("%v", NormalizeValue(v)))
		if id != "" && id != "<nil>" && id != "00000000-0000-0000-0000-000000000000" {
			return spec.ParentTable, id
		}
	}
	return "", ""
}
