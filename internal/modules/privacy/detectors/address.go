package detectors

import "regexp"

// An Indonesian address starts with a street word and goes on with parts such
// as a number, RT and RW, a village, a district, a city and a postal code. It
// counts only with one of the parts that say where exactly, so that a sentence
// about a road is not an address.

const scoreAddress = 0.8 // above names, so that a street named after a person stays one address

const (
	streetWord = `(?i:jalan|jln\.?|jl\.?|gang|gg\.?|komplek|kompleks|perumahan|perum\.?)`
	between    = `(?:\s*,\s*|\s+)`
	placeName  = `\p{Lu}[\p{L}'\-]*(?:[ \t]\p{Lu}[\p{L}'\-]*){0,2}`

	// The parts that pin an address down.
	houseNumber = `(?i:no\.?|nomor)[ \t]?\d{1,5}[A-Za-z]?(?:[/\-](?:\d{1,4}[A-Za-z]?|[A-Za-z]\b))?`
	block       = `(?i:blok)[ \t][A-Za-z]{1,3}[ \t\-]?\d{0,4}`
	rtRW        = `(?i:rt)\.?[ \t]?\d{1,3}[ \t]?(?:/[ \t]?)?(?i:rw)\.?[ \t]?\d{1,3}`
	area        = `(?:(?i:kel\.|kelurahan|desa|kec\.|kecamatan|kota|kab\.|kabupaten|provinsi|prov\.))[ \t]?` + placeName
	exact       = `(?:` + houseNumber + `|` + block + `|` + rtRW + `|` + area + `)`
	// What may follow once one exact part is there.
	more = `(?:` + exact + `|\d{5}\b)`
)

var addressPattern = regexp.MustCompile(
	// The street word and up to six words of its name.
	streetWord + `(?:[ \t]?[\p{L}0-9'.\-]{1,30}?){1,6}?` +
		`(?:` + between + exact + `){1,6}` +
		// Then more parts, and a city written without a label after a comma.
		`(?:` + between + more + `|[ \t]*,[ \t]*` + placeName + `){0,6}` +
		`(?:[ \t]\d{5}\b)?`)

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
