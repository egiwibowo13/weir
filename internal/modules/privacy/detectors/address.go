package detectors

import "regexp"

// An Indonesian address starts with a street word and goes on with parts such
// as a number, RT and RW, a village, a district, a city and a postal code. It
// counts only with one of the parts that say where exactly, so that a sentence
// about a road is not an address.

const scoreAddress = 0.8 // above names, so that a street named after a person stays one address

const (
	// The word ends there, so that "gangguan" and "jalankan" start nothing.
	streetWord = `(?i:(?:jalan|jln|jl|gang|gg|komplek|kompleks|perumahan|perum)\b\.?)`
	between    = `(?:\s*,\s*|\s+)`
	placeName  = `\p{Lu}[\p{L}'\-]{0,30}(?:[ \t]\p{Lu}[\p{L}'\-]{0,30}){0,2}`
	// Large cities count however they are written.
	city = `(?i:(?:jakarta|bandung|surabaya|medan|semarang|yogyakarta|makassar|denpasar|malang|bogor|depok|bekasi|tangerang|` +
		`surakarta|solo|palembang|balikpapan|manado|padang|pekanbaru|cirebon|samarinda|batam|banjarmasin|pontianak)` +
		`(?:[ \t](?:pusat|selatan|utara|barat|timur|kota))?\b)`
	place = `(?:` + city + `|` + placeName + `)`

	// The parts that pin an address down.
	houseNumber = `(?i:no\.?|nomor)[ \t]?\d{1,5}[A-Za-z]?(?:[/\-](?:\d{1,4}[A-Za-z]?|[A-Za-z]\b))?`
	lot         = `(?i:kav\.?|kaveling)[ \t]?\d{1,4}(?:[ \t]?-[ \t]?\d{1,4})?`
	block       = `(?i:blok)[ \t][A-Za-z]{1,3}[ \t\-]?\d{0,4}`
	rtRW        = `(?i:rt)\.?[ \t]?\d{1,3}[ \t]?(?:/[ \t]?)?(?i:rw)\.?[ \t]?\d{1,3}`
	area        = `(?:(?i:kel\.|kelurahan|desa|kec\.|kecamatan|kota|kab\.|kabupaten|provinsi|prov\.))[ \t]?` + placeName
	exact       = `(?:` + houseNumber + `|` + lot + `|` + block + `|` + rtRW + `|` + area + `)`
	// What may follow once one exact part is there.
	more = `(?:` + exact + `|\d{5}\b)`
	// A city without a label, after a comma or before a postal code.
	unlabeled = `(?:[ \t]*,[ \t]*` + place + `|[ \t]` + place + `[ \t]\d{5}\b)`
	// The name of the street, up to six words.
	street = `(?:[ \t]?[\p{L}0-9'.\-]{1,30}?){1,6}?`
)

var addressPattern = regexp.MustCompile(
	streetWord + street + `(?:` +
		// Either an exact part and then whatever follows it,
		`(?:` + between + exact + `){1,6}(?:` + between + more + `|` + unlabeled + `){0,6}` +
		// or a bare house number with a city or a postal code after it.
		`|[ \t]\d{1,4}[A-Za-z]?(?:[ \t]*,[ \t]*` + place + `(?:[ \t]\d{5}\b)?|[ \t]\d{5}\b)` +
		`)`)

func findAddresses(text string) []match {
	if !mentions(text, "jalan", "jl", "gang", "gg", "komplek", "kompleks", "perum") {
		return nil
	}
	var out []match
	scan(text, addressPattern, func(start, end int) (int, bool) {
		if wordBefore(text, start) {
			return 0, false
		}
		out = append(out, match{start, end, scoreAddress})
		return end, true
	})
	return out
}
