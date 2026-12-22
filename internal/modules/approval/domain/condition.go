package domain

// Workflow conditions.
const (
	ConditionAny           = ""
	ConditionSalesOrder    = "sales_order"
	ConditionNonSalesOrder = "non_sales_order"
)

// SelectWorkflows keeps the workflows whose condition fits the document, with the
// conditional ones first (they are more specific). The given order is otherwise kept.
func SelectWorkflows(items []ApprovalWorkflow, salesOrderLinked bool) []ApprovalWorkflow {
	want := ConditionNonSalesOrder
	if salesOrderLinked {
		want = ConditionSalesOrder
	}
	var specific, general []ApprovalWorkflow
	for _, w := range items {
		switch w.Condition {
		case want:
			specific = append(specific, w)
		case ConditionAny:
			general = append(general, w)
		}
	}
	return append(specific, general...)
}
