package domain

import "fmt"

type row struct{ name, condition string }

func group(key, title string, rows ...row) []Point {
	points := make([]Point, len(rows))
	for i, r := range rows {
		points[i] = Point{Key: fmt.Sprintf("%s.%d", key, i+1), Group: title, Name: r.name, Condition: r.condition}
	}
	return points
}

func join(groups ...[]Point) []Point {
	var out []Point
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

var (
	cleanliness = row{"Kebersihan Mesin & Area", "Bersih"}
	building    = group("gedung", "Konstruksi bangunan",
		row{"Lantai", "Tidak pecah/retak"},
		row{"Dinding", "Tidak pecah/retak"},
		row{"Langit-langit", "Tidak berlubang"})
	allClean = group("area", "Seluruh Mesin & Area", row{"Kebersihan", "Bersih"})
)

func sieve(no int) []Point {
	return group(fmt.Sprintf("ayakan%d", no), fmt.Sprintf("Mesin Ayakan %d", no),
		row{"Laker", "Normal"},
		row{"Mesh", "Tidak sobek"},
		row{"Magnet trap", "Normal dan bersih"},
		row{"Lain-lain", ""},
		cleanliness)
}

func sealer(no int) []Point {
	return group(fmt.Sprintf("sealer%d", no), fmt.Sprintf("Mesin sealer %d", no),
		row{"Elemen", "Normal"}, row{"Keseluruhan", "Normal"})
}

func sewing(no int) []Point {
	return group(fmt.Sprintf("jahit%d", no), fmt.Sprintf("Mesin jahit %d", no),
		row{"Benang", "Ada/Tidak"}, row{"Jarum", "Tidak tumpul"}, row{"Keseluruhan", "Normal"})
}

// Templates transcribes CV. Manna's paper forms MNT-003-PAM1..PAM5.
func Templates() []Template {
	return []Template{
		{Code: "PAM1", Room: "Ayak Mentah", Revision: "00", Points: join(sieve(1), sieve(2), building)},
		{Code: "PAM2", Room: "Oven", Revision: "00", Points: join(
			group("oven", "Mesin oven", row{"Gas/Kompor", "Tidak bocor/Normal"}, row{"Oven", "Normal"}, row{"Lain-lain", ""}),
			building, allClean)},
		{Code: "PAM3", Room: "Packing", Revision: "01", Points: join(
			sealer(1), sealer(2), sewing(1), sewing(2),
			group("metal", "Mesin Metal Detector",
				row{"Conveyor", "Bersih"}, row{"Sensitivitas", "Sesuai test piece"}, row{"Keseluruhan", "Normal"}),
			building, allClean)},
		{Code: "PAM4", Room: "Gula Cair", Revision: "00", Points: join(
			group("boiler", "Boiler",
				row{"Tangki - kebocoran", "Tidak bocor"},
				row{"Tangki - karat", "Tidak berkarat"},
				row{"Engsel - kelengkapan", "Jumlah engsel lengkap"},
				row{"Engsel - karat", "Tidak berkarat"},
				row{"Mur & Baut - kelengkapan", "Jumlah mur & baut lengkap"},
				row{"Mur & Baut - karat", "Tidak berkarat"},
				row{"Keseluruhan", "Normal"},
				cleanliness),
			group("lain", "Bagian Lain-lain",
				row{"Display Suhu", "Normal"},
				row{"Sensor thermocouple", "Normal"},
				row{"Keseluruhan", "Normal"},
				cleanliness),
			building)},
		{Code: "PAM5", Room: "Ayak Matang", Revision: "01", Points: join(sieve(3), building)},
	}
}

// TemplateByCode returns the template, or false when the code is unknown.
func TemplateByCode(code string) (Template, bool) {
	for _, t := range Templates() {
		if t.Code == code {
			return t, true
		}
	}
	return Template{}, false
}
