package domain

// Product lines that have their own quality attributes.
const (
	ProductLineGulaSemut = "Gula Semut"
	ProductLineGulaCair  = "Gula Cair"
	ProductLineVCO       = "VCO"
)

// ProductLineParameters are the default quality attributes per product line. They
// are informative (not gates), so they never block a production process.
func ProductLineParameters() []QCParameter {
	line := func(productLine, code, name string, t ParameterType, unit, desc string) QCParameter {
		return QCParameter{ProductLine: productLine, ProcessCode: code, Name: name, ParamType: t, UnitOfMeasure: unit, Description: desc}
	}
	return []QCParameter{
		line(ProductLineGulaSemut, "GS_SUMBER", "Sumber Bahan", ParamTypeText, "", "Asal nira / bahan baku (mis. kelapa, aren)"),
		line(ProductLineGulaSemut, "GS_BENTUK", "Bentuk", ParamTypeText, "", "Bentuk fisik produk"),
		line(ProductLineGulaSemut, "GS_MESH", "Ukuran Mesh", ParamTypeNumeric, "mesh", "Ukuran ayakan"),
		line(ProductLineGulaCair, "GC_KEKENTALAN", "Kekentalan", ParamTypeText, "", "Tingkat kekentalan sirup"),
		line(ProductLineGulaCair, "GC_WARNA", "Warna", ParamTypeText, "", "Warna produk"),
		line(ProductLineGulaCair, "GC_BRIX", "Brix", ParamTypeNumeric, "°Bx", "Kadar padatan terlarut"),
		line(ProductLineGulaCair, "GC_SULFIT", "Sulfit", ParamTypeText, "", "Hasil / klaim kandungan sulfit"),
		line(ProductLineGulaCair, "GC_GLUTEN", "Gluten", ParamTypeText, "", "Hasil / klaim kandungan gluten"),
		line(ProductLineVCO, "VCO_GRADE", "Grade (A/B/C)", ParamTypeText, "", "Kelas mutu VCO: A, B, atau C"),
	}
}
