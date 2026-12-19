package application

import (
	"context"
	"strings"
	"time"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

type QA044TraceDoc struct {
	DocumentCode  string `json:"documentCode"`
	DocumentNo    string `json:"documentNo"`
	Date          string `json:"date"`
	BatchNo       string `json:"batchNo,omitempty"`
	ProductName   string `json:"productName,omitempty"`
	Party         string `json:"party,omitempty"`
	Status        string `json:"status,omitempty"`
	Decision      string `json:"decision,omitempty"`
	ResultSummary string `json:"resultSummary,omitempty"`
}

type QA044Summary struct {
	TotalRecords int `json:"totalRecords"`
	PassedCount  int `json:"passedCount"`
	IssueCount   int `json:"issueCount"`
}

type QA044LSTReport struct {
	LotOrBatch       string          `json:"lotOrBatch"`
	Direction        string          `json:"direction"`
	DocumentCode     string          `json:"documentCode"`
	RevisionCode     string          `json:"revisionCode"`
	GeneratedAt      string          `json:"generatedAt"`
	RelatedBatches   []string        `json:"relatedBatches"`
	LotTrace         *LotTrace       `json:"lotTrace,omitempty"`
	C1Incoming       []QA044TraceDoc `json:"c1Incoming"`
	C2Production     []QA044TraceDoc `json:"c2Production"`
	C3PackagingMetal []QA044TraceDoc `json:"c3PackagingMetal"`
	C4Handover       []QA044TraceDoc `json:"c4Handover"`
	C5Delivery       []QA044TraceDoc `json:"c5Delivery"`
	C6Deviations     []QA044TraceDoc `json:"c6Deviations"`
	Summary          QA044Summary    `json:"summary"`
}

type QA044Sections struct {
	RelatedBatches   []string
	C1Incoming       []QA044TraceDoc
	C2Production     []QA044TraceDoc
	C3PackagingMetal []QA044TraceDoc
	C4Handover       []QA044TraceDoc
	C5Delivery       []QA044TraceDoc
	C6Deviations     []QA044TraceDoc
}

type QA044Reader interface {
	TraceReader
	ReadQA044Sections(ctx context.Context, lotOrBatch string, direction string) (*QA044Sections, error)
}

func GetQA044LSTReport(ctx context.Context, r QA044Reader, lotOrBatch string, direction string) (*QA044LSTReport, error) {
	query := strings.ToUpper(strings.TrimSpace(lotOrBatch))
	if query == "" {
		return nil, apperrors.NewBadRequest("Nomor lot atau batch wajib diisi")
	}
	dir := strings.ToLower(strings.TrimSpace(direction))
	if dir != "backward" && dir != "forward" {
		dir = "both"
	}

	lotTrace, err := TraceLot(ctx, r, query)
	if err != nil {
		return nil, err
	}
	sections, err := r.ReadQA044Sections(ctx, query, dir)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membaca data traceability QA-044-LST")
	}

	report := &QA044LSTReport{
		LotOrBatch:       query,
		Direction:        dir,
		DocumentCode:     "QA-044-LST",
		RevisionCode:     "00",
		GeneratedAt:      time.Now().Format("2006-01-02 15:04"),
		RelatedBatches:   sections.RelatedBatches,
		LotTrace:         lotTrace,
		C1Incoming:       sections.C1Incoming,
		C2Production:     sections.C2Production,
		C3PackagingMetal: sections.C3PackagingMetal,
		C4Handover:       sections.C4Handover,
		C5Delivery:       sections.C5Delivery,
		C6Deviations:     sections.C6Deviations,
	}

	all := make([]QA044TraceDoc, 0)
	all = append(all, report.C1Incoming...)
	all = append(all, report.C2Production...)
	all = append(all, report.C3PackagingMetal...)
	all = append(all, report.C4Handover...)
	all = append(all, report.C5Delivery...)
	all = append(all, report.C6Deviations...)

	report.Summary.TotalRecords = len(all)
	for _, d := range all {
		st := strings.ToLower(d.Status + " " + d.Decision)
		if strings.Contains(st, "ditolak") || strings.Contains(st, "fail") || strings.Contains(st, "reject") || strings.Contains(st, "alert") || strings.Contains(st, "re_") {
			report.Summary.IssueCount++
		} else {
			report.Summary.PassedCount++
		}
	}
	return report, nil
}

// ─── Real Multi-Form QC Report Summary ────────────────────────────────────────

type QCFormSummaryRow struct {
	FormCode        string  `json:"formCode"`
	FormName        string  `json:"formName"`
	Category        string  `json:"category"`
	TotalCount      int64   `json:"totalCount"`
	PassedCount     int64   `json:"passedCount"`
	FailedCount     int64   `json:"failedCount"`
	PostedCount     int64   `json:"postedCount"`
	PassRatePercent float64 `json:"passRatePercent"`
}

type QCReportSummaryDTO struct {
	PeriodFrom      string             `json:"periodFrom"`
	PeriodTo        string             `json:"periodTo"`
	TotalRecords    int64              `json:"totalRecords"`
	TotalPassed     int64              `json:"totalPassed"`
	TotalFailed     int64              `json:"totalFailed"`
	OverallPassRate float64            `json:"overallPassRate"`
	BrontolTotal    int64              `json:"brontolTotal"`
	BrontolOpen     int64              `json:"brontolOpen"`
	Forms           []QCFormSummaryRow `json:"forms"`
}

type QCReportSummaryReader interface {
	ReadQCReportSummary(ctx context.Context, fromDate, toDate string) (*QCReportSummaryDTO, error)
}

func GetQCReportSummary(ctx context.Context, r QCReportSummaryReader, fromDate, toDate string) (*QCReportSummaryDTO, error) {
	summary, err := r.ReadQCReportSummary(ctx, strings.TrimSpace(fromDate), strings.TrimSpace(toDate))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menghitung ringkasan laporan QC")
	}
	return summary, nil
}
