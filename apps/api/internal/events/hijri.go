package events

import "time"

type HijriDate struct {
	GregorianDate string `json:"gregorian_date"`
	Day           int    `json:"hijri_day"`
	Month         int    `json:"hijri_month"`
	Year          int    `json:"hijri_year"`
	Source        string `json:"source"`
	SourceVersion string `json:"source_version"`
	IsEstimate    bool   `json:"is_estimate"`
}

// hijri menghitung kalender tabular civil: siklus 30 tahun, bulan 30/29 hari bergantian.
// Hasilnya perkiraan; dapat berbeda sehari dari penetapan resmi (PRD 17.2).
func hijri(day time.Time) (year, month, date int) {
	// 1 Muharram 1 H jatuh 492.148 hari sebelum 1 Januari 1970.
	days := int(day.Unix()/86400) + 492148
	year = (30*days + 10646) / 10631
	days -= (year-1)*354 + (3+11*year)/30
	month = min(2*days/59, 11)
	return year, month + 1, days - (59*month+1)/2 + 1
}

// hijriDates memetakan setiap tanggal WITA pada [start, end).
func hijriDates(start, end time.Time) []HijriDate {
	out := []HijriDate{}
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		y, m, d := hijri(day)
		out = append(out, HijriDate{day.Format(time.DateOnly), d, m, y, "calculated", "tabular-civil", true})
	}
	return out
}
