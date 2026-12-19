package infrastructure

import (
	"context"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	"gorm.io/gorm"
)

func NewQA044Reader(db *gorm.DB) application.QA044Reader {
	return &traceReader{db: db}
}

func NewQCReportSummaryReader(db *gorm.DB) application.QCReportSummaryReader {
	return &traceReader{db: db}
}

func (r *traceReader) ReadQA044Sections(ctx context.Context, lotOrBatch string, direction string) (*application.QA044Sections, error) {
	key := strings.ToUpper(strings.TrimSpace(lotOrBatch))
	sec := &application.QA044Sections{
		RelatedBatches:   []string{key},
		C1Incoming:       []application.QA044TraceDoc{},
		C2Production:     []application.QA044TraceDoc{},
		C3PackagingMetal: []application.QA044TraceDoc{},
		C4Handover:       []application.QA044TraceDoc{},
		C5Delivery:       []application.QA044TraceDoc{},
		C6Deviations:     []application.QA044TraceDoc{},
	}

	batchSet := map[string]bool{key: true}
	addBatch := func(b string) {
		u := strings.ToUpper(strings.TrimSpace(b))
		if u != "" && !batchSet[u] {
			batchSet[u] = true
			sec.RelatedBatches = append(sec.RelatedBatches, u)
		}
	}

	// Expand genealogy (backward parent lots & forward child batches)
	var genRows []struct {
		OrderNumber      string
		ParentBatchNo    string
		ChildBatchNo     string
		ChildProductName string
		QuantityUsed     float64
		CreatedAt        string
	}
	if direction != "forward" {
		_ = r.db.WithContext(ctx).Table("manufacturing_batch_genealogy").
			Select("order_number, parent_batch_no, child_batch_no, child_product_name, quantity_used").
			Where("UPPER(child_batch_no) = ?", key).Scan(&genRows).Error
		for _, g := range genRows {
			addBatch(g.ParentBatchNo)
		}
	}
	if direction != "backward" {
		var fwdRows []struct {
			OrderNumber      string
			ParentBatchNo    string
			ChildBatchNo     string
			ChildProductName string
			QuantityUsed     float64
		}
		_ = r.db.WithContext(ctx).Table("manufacturing_batch_genealogy").
			Select("order_number, parent_batch_no, child_batch_no, child_product_name, quantity_used").
			Where("UPPER(parent_batch_no) = ?", key).Scan(&fwdRows).Error
		for _, g := range fwdRows {
			addBatch(g.ChildBatchNo)
		}
	}

	batches := sec.RelatedBatches

	// C.1 Incoming: PBD + LBM -> CAS + PBK
	var pbdRows []struct {
		DocumentNo, CheckDate, SupplierName, ProductName, BatchNo, LBMNo, InspectionDecision, OverallStatus string
		MoistureContent                                                                                     float64
	}
	_ = r.db.WithContext(ctx).Table("qc_raw_material_incoming_checks").
		Select("document_no, check_date, supplier_name, product_name, batch_no, lbm_no, inspection_decision, overall_status, COALESCE(moisture_content, 0) AS moisture_content").
		Where("deleted_at IS NULL AND (UPPER(batch_no) IN ? OR UPPER(item_code) IN ?)", batches, batches).
		Scan(&pbdRows).Error
	lbmSet := map[string]bool{}
	for _, x := range pbdRows {
		if x.LBMNo != "" {
			lbmSet[strings.ToUpper(strings.TrimSpace(x.LBMNo))] = true
		}
		sec.C1Incoming = append(sec.C1Incoming, application.QA044TraceDoc{
			DocumentCode:  "QC-002-PBD",
			DocumentNo:    x.DocumentNo,
			Date:          x.CheckDate,
			BatchNo:       x.BatchNo,
			ProductName:   x.ProductName,
			Party:         x.SupplierName,
			Status:        x.OverallStatus,
			Decision:      x.InspectionDecision,
			ResultSummary: fmt.Sprintf("LBM %s | Moisture %.2f%%", x.LBMNo, x.MoistureContent),
		})
	}
	if len(lbmSet) > 0 {
		lbms := make([]string, 0, len(lbmSet))
		for k := range lbmSet {
			lbms = append(lbms, k)
		}
		var casRows []struct {
			DocumentNo, CheckDate, DriverName, CompanyOrigin, LicensePlate, OverallStatus string
		}
		_ = r.db.WithContext(ctx).Table("qc_supplier_armada_checks").
			Select("document_no, check_date, driver_name, company_origin, license_plate, overall_status").
			Where("deleted_at IS NULL AND UPPER(lbm_no) IN ?", lbms).Scan(&casRows).Error
		for _, c := range casRows {
			sec.C1Incoming = append(sec.C1Incoming, application.QA044TraceDoc{
				DocumentCode:  "QC-007-CAS",
				DocumentNo:    c.DocumentNo,
				Date:          c.CheckDate,
				Party:         c.CompanyOrigin,
				Status:        c.OverallStatus,
				ResultSummary: fmt.Sprintf("Supir: %s (%s)", c.DriverName, c.LicensePlate),
			})
		}
		var pbkRows []struct {
			DocumentNo, CheckDate, SupplierName, ItemName, MaterialType, OverallStatus string
		}
		_ = r.db.WithContext(ctx).Table("qc_packaging_quality_checks").
			Select("document_no, check_date, supplier_name, item_name, material_type, overall_status").
			Where("deleted_at IS NULL AND UPPER(lbm_no) IN ?", lbms).Scan(&pbkRows).Error
		for _, p := range pbkRows {
			sec.C1Incoming = append(sec.C1Incoming, application.QA044TraceDoc{
				DocumentCode:  "QC-003-PBK",
				DocumentNo:    p.DocumentNo,
				Date:          p.CheckDate,
				ProductName:   p.ItemName,
				Party:         p.SupplierName,
				Status:        p.OverallStatus,
				ResultSummary: p.MaterialType,
			})
		}
	}

	// C.2 Production: MNA, MNO, MNC, MPN, LHP
	var mnaRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, MachineNo, MeshSize, OverallStatus string
	}
	_ = r.db.WithContext(ctx).Table("qc_sieving_monitoring_logs").
		Select("document_no, check_date, batch_no, product_name, machine_no, mesh_size, overall_status").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&mnaRows).Error
	for _, m := range mnaRows {
		sec.C2Production = append(sec.C2Production, application.QA044TraceDoc{
			DocumentCode:  "QC-009-MNA",
			DocumentNo:    m.DocumentNo,
			Date:          m.CheckDate,
			BatchNo:       m.BatchNo,
			ProductName:   m.ProductName,
			Status:        m.OverallStatus,
			ResultSummary: fmt.Sprintf("Mesin %s (%s)", m.MachineNo, m.MeshSize),
		})
	}

	var mnoRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, OvenNo, OverallStatus string
		FinalMoisture                                                      float64
	}
	_ = r.db.WithContext(ctx).Table("qc_oven_monitoring_logs").
		Select("document_no, check_date, batch_no, product_name, oven_no, overall_status, final_moisture").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&mnoRows).Error
	for _, m := range mnoRows {
		sec.C2Production = append(sec.C2Production, application.QA044TraceDoc{
			DocumentCode:  "QC-012-MNO",
			DocumentNo:    m.DocumentNo,
			Date:          m.CheckDate,
			BatchNo:       m.BatchNo,
			ProductName:   m.ProductName,
			Status:        m.OverallStatus,
			ResultSummary: fmt.Sprintf("%s | Moisture Akhir %.2f%%", m.OvenNo, m.FinalMoisture),
		})
	}

	var mncRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, OverallStatus string
		HeatingTemp, FinalBrix                                     float64
	}
	_ = r.db.WithContext(ctx).Table("qc_liquid_sugar_processing_logs").
		Select("document_no, check_date, batch_no, product_name, overall_status, heating_temp, final_brix").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&mncRows).Error
	for _, m := range mncRows {
		sec.C2Production = append(sec.C2Production, application.QA044TraceDoc{
			DocumentCode:  "QC-014-MNC",
			DocumentNo:    m.DocumentNo,
			Date:          m.CheckDate,
			BatchNo:       m.BatchNo,
			ProductName:   m.ProductName,
			Status:        m.OverallStatus,
			ResultSummary: fmt.Sprintf("Heating %.1f°C | Brix %.1f", m.HeatingTemp, m.FinalBrix),
		})
	}

	var mpnRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, OverallStatus string
		FinalTemp                                                  float64
	}
	_ = r.db.WithContext(ctx).Table("qc_liquid_sugar_cooling_logs").
		Select("document_no, check_date, batch_no, product_name, overall_status, final_temp").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&mpnRows).Error
	for _, m := range mpnRows {
		sec.C2Production = append(sec.C2Production, application.QA044TraceDoc{
			DocumentCode:  "QC-051-MPN",
			DocumentNo:    m.DocumentNo,
			Date:          m.CheckDate,
			BatchNo:       m.BatchNo,
			ProductName:   m.ProductName,
			Status:        m.OverallStatus,
			ResultSummary: fmt.Sprintf("Suhu Pendinginan %.1f°C", m.FinalTemp),
		})
	}

	var lhpRows []struct {
		ReportNo, PackingDate, OrderNumber, Status, BatchNo, ProductName string
		TotalWeightKg                                                     float64
	}
	_ = r.db.WithContext(ctx).Table("manufacturing_production_output_report_items AS li").
		Select("l.report_no, l.packing_date, l.order_number, l.status, li.batch_no, li.product_name, li.total_weight_kg").
		Joins("JOIN manufacturing_production_output_reports l ON l.id = li.report_id").
		Where("li.deleted_at IS NULL AND l.deleted_at IS NULL AND (UPPER(li.batch_no) IN ? OR UPPER(li.raw_material_code) IN ?)", batches, batches).
		Scan(&lhpRows).Error
	for _, l := range lhpRows {
		sec.C2Production = append(sec.C2Production, application.QA044TraceDoc{
			DocumentCode:  "PRO-002-LHP",
			DocumentNo:    l.ReportNo,
			Date:          l.PackingDate,
			BatchNo:       l.BatchNo,
			ProductName:   l.ProductName,
			Status:        l.Status,
			ResultSummary: fmt.Sprintf("Order %s | %.2f kg", l.OrderNumber, l.TotalWeightKg),
		})
	}

	// C.3 Packaging & Metal: PLK, PJD, PJC, VMD, DrumClosure
	var pjdRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, InspectionDecision string
		MoistureContent                                                 float64
	}
	_ = r.db.WithContext(ctx).Table("qc_finished_goods_inspection_logs").
		Select("document_no, check_date, batch_no, product_name, inspection_decision, moisture_content").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&pjdRows).Error
	for _, p := range pjdRows {
		sec.C3PackagingMetal = append(sec.C3PackagingMetal, application.QA044TraceDoc{
			DocumentCode:  "QC-004-PJD",
			DocumentNo:    p.DocumentNo,
			Date:          p.CheckDate,
			BatchNo:       p.BatchNo,
			ProductName:   p.ProductName,
			Decision:      p.InspectionDecision,
			ResultSummary: fmt.Sprintf("Moisture %.2f%%", p.MoistureContent),
		})
	}

	var pjcRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductName, InspectionDecision string
		BrixValue                                                       float64
	}
	_ = r.db.WithContext(ctx).Table("qc_liquid_sugar_finished_goods_logs").
		Select("document_no, check_date, batch_no, product_name, inspection_decision, brix_value").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&pjcRows).Error
	for _, p := range pjcRows {
		sec.C3PackagingMetal = append(sec.C3PackagingMetal, application.QA044TraceDoc{
			DocumentCode:  "QC-015-PJC",
			DocumentNo:    p.DocumentNo,
			Date:          p.CheckDate,
			BatchNo:       p.BatchNo,
			ProductName:   p.ProductName,
			Decision:      p.InspectionDecision,
			ResultSummary: fmt.Sprintf("Brix %.1f", p.BrixValue),
		})
	}

	var plkRows []struct {
		DocumentNo, CheckDate, BatchNo, OverallDecision, FairtradeStatus string
	}
	_ = r.db.WithContext(ctx).Table("qc_packaging_label_checks").
		Select("document_no, check_date, batch_no, overall_decision, fairtrade_status").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&plkRows).Error
	for _, p := range plkRows {
		sec.C3PackagingMetal = append(sec.C3PackagingMetal, application.QA044TraceDoc{
			DocumentCode:  "QC-016-PLK",
			DocumentNo:    p.DocumentNo,
			Date:          p.CheckDate,
			BatchNo:       p.BatchNo,
			Decision:      p.OverallDecision,
			ResultSummary: p.FairtradeStatus,
		})
	}

	var vmdRows []struct {
		DocumentNo, CheckDate, BatchNo, ProductType, Location, OverallStatus string
	}
	_ = r.db.WithContext(ctx).Table("qc_metal_detector_verification_logs").
		Select("document_no, check_date, batch_no, product_type, location, overall_status").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&vmdRows).Error
	for _, v := range vmdRows {
		sec.C3PackagingMetal = append(sec.C3PackagingMetal, application.QA044TraceDoc{
			DocumentCode:  "QC-017-VMD",
			DocumentNo:    v.DocumentNo,
			Date:          v.CheckDate,
			BatchNo:       v.BatchNo,
			ProductName:   v.ProductType,
			Status:        v.OverallStatus,
			ResultSummary: v.Location,
		})
	}

	var mpdRows []struct {
		DocumentNo, CheckDate, BatchNo, DrumNo, SealNo, OverallStatus string
	}
	_ = r.db.WithContext(ctx).Table("qc_drum_closure_monitoring_logs").
		Select("document_no, check_date, batch_no, drum_no, seal_no, overall_status").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&mpdRows).Error
	for _, d := range mpdRows {
		sec.C3PackagingMetal = append(sec.C3PackagingMetal, application.QA044TraceDoc{
			DocumentCode:  "QC-052-MPD",
			DocumentNo:    d.DocumentNo,
			Date:          d.CheckDate,
			BatchNo:       d.BatchNo,
			Status:        d.OverallStatus,
			ResultSummary: fmt.Sprintf("Drum %s / Segel %s", d.DrumNo, d.SealNo),
		})
	}

	// C.4 Handover (LST)
	var lstRows []struct {
		ReportNo, HandoverDate, BatchNo, ItemName, Status, VerifiedByQC, ReceivedByWarehouse string
		UnitKg                                                                               float64
	}
	_ = r.db.WithContext(ctx).Table("manufacturing_handover_report_items AS hi").
		Select("h.report_no, h.handover_date, hi.batch_no, hi.item_name, h.status, h.verified_by_qc, h.received_by_warehouse, hi.unit_kg").
		Joins("JOIN manufacturing_handover_reports h ON h.id = hi.report_id").
		Where("hi.deleted_at IS NULL AND h.deleted_at IS NULL AND UPPER(hi.batch_no) IN ?", batches).
		Scan(&lstRows).Error
	for _, h := range lstRows {
		sec.C4Handover = append(sec.C4Handover, application.QA044TraceDoc{
			DocumentCode:  "GDG-009-LST",
			DocumentNo:    h.ReportNo,
			Date:          h.HandoverDate,
			BatchNo:       h.BatchNo,
			ProductName:   h.ItemName,
			Party:         h.ReceivedByWarehouse,
			Status:        h.Status,
			ResultSummary: fmt.Sprintf("%.2f kg | QC: %s", h.UnitKg, h.VerifiedByQC),
		})
	}

	// C.5 Delivery & Container (DO + CCO)
	deliveries, _ := r.Deliveries(ctx, batches)
	for _, d := range deliveries {
		sec.C5Delivery = append(sec.C5Delivery, application.QA044TraceDoc{
			DocumentCode:  "DO / CCO",
			DocumentNo:    d.DeliveryNumber,
			Date:          d.DeliveryDate,
			BatchNo:       d.BatchNo,
			Party:         d.CustomerName,
			Status:        d.Status,
			ResultSummary: fmt.Sprintf("SO %s | Container %s | Seal %s | CCO %s | Qty %.2f", d.SONumber, d.ContainerNumber, d.SealNumber, d.CCODocumentNo, d.Quantity),
		})
	}

	// C.6 Deviations: Brontol & Returns
	var brtRows []struct {
		ReportNo, ReportDate, BatchNo, ProductName, SourceStage, ActionDisposition, Status string
		Quantity                                                                           float64
	}
	_ = r.db.WithContext(ctx).Table("qc_brontol_reports").
		Select("report_no, report_date, batch_no, product_name, source_stage, action_disposition, status, quantity").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&brtRows).Error
	for _, b := range brtRows {
		sec.C6Deviations = append(sec.C6Deviations, application.QA044TraceDoc{
			DocumentCode:  "REP-013-KSB",
			DocumentNo:    b.ReportNo,
			Date:          b.ReportDate,
			BatchNo:       b.BatchNo,
			ProductName:   b.ProductName,
			Status:        b.Status,
			Decision:      b.ActionDisposition,
			ResultSummary: fmt.Sprintf("Stage %s | %.2f kg", b.SourceStage, b.Quantity),
		})
	}

	var retRows []struct {
		ReturnNo, ReturnDate, BatchNo, ProductName, SupplierName, Status string
		ReturnQuantity                                                   float64
	}
	_ = r.db.WithContext(ctx).Table("qc_reject_return_reports").
		Select("return_no, return_date, batch_no, product_name, supplier_name, status, return_quantity").
		Where("deleted_at IS NULL AND UPPER(batch_no) IN ?", batches).Scan(&retRows).Error
	for _, rt := range retRows {
		sec.C6Deviations = append(sec.C6Deviations, application.QA044TraceDoc{
			DocumentCode:  "RTR-SUP",
			DocumentNo:    rt.ReturnNo,
			Date:          rt.ReturnDate,
			BatchNo:       rt.BatchNo,
			ProductName:   rt.ProductName,
			Party:         rt.SupplierName,
			Status:        rt.Status,
			ResultSummary: fmt.Sprintf("Retur %.2f", rt.ReturnQuantity),
		})
	}

	return sec, nil
}

func (r *traceReader) ReadQCReportSummary(ctx context.Context, fromDate, toDate string) (*application.QCReportSummaryDTO, error) {
	type statSpec struct {
		code, name, category, table, dateCol, whereExpr, passExpr, postedExpr string
	}
	specs := []statSpec{
		{"QC-INSP", "Inspeksi Parameter Mutu", "Umum", "qc_inspections", "SUBSTR(inspected_at::text, 1, 10)", "", "overall_status = 'passed' AND is_voided = false", "overall_status = 'passed'"},
		{"QC-027-CPH", "Personal Hygiene (CPH)", "GMP & Sanitasi", "qc_personal_hygiene_checks", "check_date", "", "is_passed = true", "document_status = 'posted'"},
		{"PRO-006-SSO", "Sarana Sebelum Operasional (SSO)", "GMP & Sanitasi", "qc_preop_sanitation_checks", "check_date", "", "status = 'approved'", "document_status = 'posted'"},
		{"PRO-008-CPA", "Pembersihan Alat (CPA)", "GMP & Sanitasi", "qc_equipment_cleaning_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-002-PBD", "Barang Datang (PBD)", "Incoming Material", "qc_raw_material_incoming_checks", "check_date", "", "UPPER(inspection_decision) = 'LOLOS'", "document_status = 'posted'"},
		{"QC-003-PBK", "Kualitas Kemasan (PBK)", "Incoming Material", "qc_packaging_quality_checks", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-007-CAS", "Armada Supplier (CAS)", "Incoming Material", "qc_supplier_armada_checks", "check_date", "", "overall_status = 'cleared'", "document_status = 'posted'"},
		{"QC-009-MNA", "Monitoring Pengayakan (MNA)", "Produksi Gula Semut", "qc_sieving_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-038-CMT", "Magnet Trap (CMT)", "Produksi Gula Semut", "qc_magnet_trap_logs", "check_date", "", "overall_status = 'cleared'", "document_status = 'posted'"},
		{"QC-049-MNM", "Mur & Baut Ayakan (MNM)", "Produksi Gula Semut", "qc_mesh_bolt_monitoring_logs", "check_date", "form_type = 'MNM'", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-044-MNB", "Mur Baut Tangki Gula Cair (MNB)", "Liquid Sugar", "qc_mesh_bolt_monitoring_logs", "check_date", "form_type = 'MNB'", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-054-MBB", "Mur & Baut Mesin Brontol (MBB)", "Produksi Gula Semut", "qc_mesh_bolt_monitoring_logs", "check_date", "form_type = 'MBB'", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-045-MNP", "Proses Penyaringan Gula Cair (MNP)", "Liquid Sugar", "qc_filter_mesh_monitoring_logs", "check_date", "category = 'gula_cair'", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-045-MMV", "Kondisi Mesh VCO (MMV)", "VCO", "qc_filter_mesh_monitoring_logs", "check_date", "category = 'vco'", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-055-MPB", "Bilah Pisau Mesin Brontol (MPB)", "Produksi Gula Semut", "qc_brontol_blade_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-012-MNO", "Monitoring Oven (MNO)", "Produksi Gula Semut", "qc_oven_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"PRO-007-CPP", "Pemakaian & Pembersihan MD/X-Ray (CPP)", "Packing & Metal CCP", "qc_metal_detector_cleaning_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-017-VMD", "Verifikasi Metal Detector (VMD)", "Packing & Metal CCP", "qc_metal_detector_verification_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-011-MNJ", "Monitoring Jarum (MNJ)", "Packing & Metal CCP", "qc_needle_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-039-MNG", "Monitoring Gunting (MNG)", "Packing & Metal CCP", "qc_scissor_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-004-PJD", "Produk Jadi Gula Semut (PJD)", "Produk Jadi & Ekspor", "qc_finished_goods_inspection_logs", "check_date", "", "LOWER(inspection_decision) = 'lolos'", "document_status = 'posted'"},
		{"QC-016-PLK", "Label & Kemasan Produk (PLK)", "Produk Jadi & Ekspor", "qc_packaging_label_checks", "check_date", "", "LOWER(overall_decision) = 'lolos'", "document_status = 'posted'"},
		{"QC-008-CCO", "Checklist Container Ekspor (CCO)", "Produk Jadi & Ekspor", "qc_container_checklists", "check_date", "", "LOWER(overall_decision) = 'lolos'", "document_status = 'posted'"},
		{"QC-057-MSS", "Suhu Sterilisasi Gula Cair (MSS)", "Liquid Sugar", "qc_sterilization_temp_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-041-PVK", "Visual Kemasan Gula Cair (PVK)", "Liquid Sugar", "qc_liquid_packaging_visual_checks", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-047-MNC", "Pengolahan Gula Cair (MNC)", "Liquid Sugar", "qc_liquid_sugar_processing_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-051-MPN", "Pendinginan Nectar Syrup (MPN)", "Liquid Sugar", "qc_liquid_sugar_cooling_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-052-MPD", "Penutupan Drum (MPD)", "Liquid Sugar", "qc_drum_closure_monitoring_logs", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
		{"QC-048-PJC", "Produk Jadi Gula Cair (PJC)", "Liquid Sugar", "qc_liquid_sugar_finished_goods_logs", "check_date", "", "UPPER(inspection_decision) = 'LOLOS'", "document_status = 'posted'"},
		{"QC-055-VHC1", "Verifikasi Hasil Cuci (VHC)", "Liquid Sugar", "qc_liquid_sugar_wash_verifications", "check_date", "", "overall_status = 'passed'", "document_status = 'posted'"},
	}

	out := &application.QCReportSummaryDTO{
		PeriodFrom: fromDate,
		PeriodTo:   toDate,
		Forms:      make([]application.QCFormSummaryRow, 0, len(specs)),
	}

	for _, s := range specs {
		var row struct {
			TotalCount  int64
			PassedCount int64
			PostedCount int64
		}
		q := r.db.WithContext(ctx).Table(s.table).
			Select(fmt.Sprintf("COUNT(*) AS total_count, SUM(CASE WHEN (%s) THEN 1 ELSE 0 END) AS passed_count, SUM(CASE WHEN (%s) THEN 1 ELSE 0 END) AS posted_count", s.passExpr, s.postedExpr)).
			Where("deleted_at IS NULL")
		if s.whereExpr != "" {
			q = q.Where(s.whereExpr)
		}
		if fromDate != "" {
			q = q.Where(s.dateCol+" >= ?", fromDate)
		}
		if toDate != "" {
			q = q.Where(s.dateCol+" <= ?", toDate)
		}
		if err := q.Scan(&row).Error; tolerateMissing(err) != nil {
			return nil, err
		}
		failed := row.TotalCount - row.PassedCount
		rate := 100.0
		if row.TotalCount > 0 {
			rate = float64(row.PassedCount) * 100 / float64(row.TotalCount)
		}
		out.Forms = append(out.Forms, application.QCFormSummaryRow{
			FormCode:        s.code,
			FormName:        s.name,
			Category:        s.category,
			TotalCount:      row.TotalCount,
			PassedCount:     row.PassedCount,
			FailedCount:     failed,
			PostedCount:     row.PostedCount,
			PassRatePercent: rate,
		})
		out.TotalRecords += row.TotalCount
		out.TotalPassed += row.PassedCount
		out.TotalFailed += failed
	}

	if out.TotalRecords > 0 {
		out.OverallPassRate = float64(out.TotalPassed) * 100 / float64(out.TotalRecords)
	} else {
		out.OverallPassRate = 100.0
	}

	_ = r.db.WithContext(ctx).Table("qc_brontol_reports").Where("deleted_at IS NULL").Count(&out.BrontolTotal).Error
	_ = r.db.WithContext(ctx).Table("qc_brontol_reports").Where("deleted_at IS NULL AND status IN ?", []string{"recorded", "hold"}).Count(&out.BrontolOpen).Error
	return out, nil
}
