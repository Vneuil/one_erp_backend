package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeTrace struct{ withUsage bool }

func (f fakeTrace) Receipts(_ context.Context, lot string) ([]TraceReceipt, error) {
	if lot != "LOT-1" {
		return nil, nil
	}
	s := uuid.New()
	return []TraceReceipt{{ReceiptNo: "GR-1", LotNumber: lot, SupplierID: &s}}, nil
}
func (f fakeTrace) Inspections(_ context.Context, b []string) ([]TraceInspection, error) {
	if b[0] == "LOT-1" {
		return []TraceInspection{{InspectionNo: "QC-1", BatchNo: "LOT-1"}}, nil
	}
	return nil, nil
}
func (f fakeTrace) Usage(context.Context, string) ([]TraceUsage, error) {
	if f.withUsage {
		return []TraceUsage{{ChildBatchNo: "FG-9"}, {ChildBatchNo: "FG-9"}}, nil
	}
	return nil, nil
}
func (f fakeTrace) SupplierCerts(context.Context, []uuid.UUID) ([]SupplierCertInfo, error) {
	return nil, nil
}

func TestTraceLotFollowsForwardAndReportsGaps(t *testing.T) {
	tr, err := TraceLot(context.Background(), fakeTrace{withUsage: true}, " lot-1 ")
	if err != nil || !tr.Found || len(tr.ReceiptQC) != 1 {
		t.Fatalf("receipt and QC must be linked: %v %+v", err, tr)
	}
	if len(tr.FinishedBatches) != 1 || tr.FinishedBatches[0] != "FG-9" {
		t.Fatalf("finished batches must be de-duplicated: %+v", tr.FinishedBatches)
	}
	hasCOIGap := false
	for _, g := range tr.Gaps {
		if g == "Finished batches have no QC inspection yet, so no COI can be issued" {
			hasCOIGap = true
		}
	}
	if !hasCOIGap {
		t.Fatalf("missing COI gap: %v", tr.Gaps)
	}
	if nf, _ := TraceLot(context.Background(), fakeTrace{}, "nope"); nf.Found {
		t.Fatal("unknown lot must not be found")
	}
	if _, err := TraceLot(context.Background(), fakeTrace{}, "  "); err == nil {
		t.Fatal("empty lot is a bad request")
	}
}

type fakeQA044Reader struct {
	fakeTrace
}

func (f fakeQA044Reader) Deliveries(_ context.Context, batchNos []string) ([]TraceDelivery, error) {
	return []TraceDelivery{{DeliveryNumber: "DO-001", BatchNo: batchNos[0], CustomerName: "Buyer EU", Quantity: 500}}, nil
}

func (f fakeQA044Reader) ReadQA044Sections(_ context.Context, _ string, _ string) (*QA044Sections, error) {
	return &QA044Sections{
		RelatedBatches:   []string{"LOT-1", "FG-9"},
		C1Incoming:       []QA044TraceDoc{{DocumentCode: "QC-002-PBD", DocumentNo: "PBD-1", Status: "passed", Decision: "LOLOS"}},
		C2Production:     []QA044TraceDoc{{DocumentCode: "PRO-002-LHP", DocumentNo: "LHP-1", Status: "posted"}},
		C3PackagingMetal: []QA044TraceDoc{{DocumentCode: "QC-004-PJD", DocumentNo: "PJD-1", Decision: "ditolak"}},
		C4Handover:       []QA044TraceDoc{{DocumentCode: "GDG-009-LST", DocumentNo: "LST-1", Status: "verified_qc"}},
		C5Delivery:       []QA044TraceDoc{{DocumentCode: "DO / CCO", DocumentNo: "DO-001", Status: "shipped"}},
		C6Deviations:     []QA044TraceDoc{{DocumentCode: "REP-013-KSB", DocumentNo: "BRT-1", Status: "recorded"}},
	}, nil
}

type fakeReportReader struct{}

func (fakeReportReader) ReadQCReportSummary(_ context.Context, from, to string) (*QCReportSummaryDTO, error) {
	return &QCReportSummaryDTO{
		PeriodFrom: from, PeriodTo: to, TotalRecords: 10, TotalPassed: 9, TotalFailed: 1, OverallPassRate: 90,
		Forms: []QCFormSummaryRow{{FormCode: "QC-002-PBD", TotalCount: 10, PassedCount: 9, FailedCount: 1, PassRatePercent: 90}},
	}, nil
}

func TestQA044LSTReport_and_Summary(t *testing.T) {
	rep, err := GetQA044LSTReport(context.Background(), fakeQA044Reader{fakeTrace{withUsage: true}}, "lot-1", "both")
	if err != nil {
		t.Fatalf("GetQA044LSTReport failed: %v", err)
	}
	if rep.DocumentCode != "QA-044-LST" || len(rep.LotTrace.Deliveries) != 1 || rep.Summary.TotalRecords != 6 || rep.Summary.IssueCount != 1 {
		t.Errorf("unexpected QA-044-LST report: %+v", rep)
	}

	sum, err := GetQCReportSummary(context.Background(), fakeReportReader{}, "2026-12-01", "2026-12-31")
	if err != nil || sum.TotalRecords != 10 || sum.OverallPassRate != 90 {
		t.Fatalf("unexpected QCReportSummary: %+v (err=%v)", sum, err)
	}
}
