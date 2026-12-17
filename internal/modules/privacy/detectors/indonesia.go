package detectors

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PackIndonesia is the detector pack for Indonesian identifiers.
const PackIndonesia = "indonesia"

// Several of these numbers share a shape, so the words around a number decide.
// A score with such a word beats the card and phone detectors. A NIK without
// one stays below the card detector: a card number can look like a NIK, and
// calling it a NIK would lower its data class.
const (
	scoreKK      = 0.99
	scoreNPWP    = 0.98
	scoreBPJS    = 0.97
	scoreNIKNear = 0.97
	scoreNIK     = 0.9
	scoreBank    = 0.7 // below phones, which are often quoted next to a bank
	scorePlate   = 0.6
)

const contextWindow = 40 // characters on either side of a number

// Indonesia returns the detectors of the indonesia pack.
func Indonesia() []Detector {
	return []Detector{
		detector{"ID_NIK", PackIndonesia, findNIKs},
		detector{"ID_NPWP", PackIndonesia, findNPWPs},
		detector{"ID_KK", PackIndonesia, findKKs},
		detector{"ID_BPJS", PackIndonesia, findBPJS},
		detector{"ID_BANK_ACCOUNT", PackIndonesia, findBankAccounts},
		detector{"ID_PLATE", PackIndonesia, findPlates},
		detector{"PERSON", PackIndonesia, findPeople},
		detector{"ADDRESS", PackIndonesia, findAddresses},
	}
}

var (
	sixteenPattern  = regexp.MustCompile(`\d{16}|\d{4}(?:[ .\-]\d{4}){3}|\d{6}[ .\-]\d{6}[ .\-]\d{4}`)
	npwpFormatted   = regexp.MustCompile(`\d{2}\.\d{3}\.\d{3}\.\d-\d{3}\.\d{3}`)
	npwpPlain       = regexp.MustCompile(`\d{15,16}`)
	bpjsPattern     = regexp.MustCompile(`\d{13}`)
	accountPattern  = regexp.MustCompile(`\d{10,16}|\d{3,5}(?:[.\-]\d{2,8}){1,3}`)
	thousandPattern = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+$`)
	platePattern    = regexp.MustCompile(`([A-Z]{1,2})([ \-]?)([1-9]\d{0,3})([ \-]?)([A-Z]{1,3})`)
	longNumber      = regexp.MustCompile(`\d{10,}`)

	identityWords = regexp.MustCompile(`(?i)(kartu[ _]keluarga|no(?:mor)?[ _]?kk|kk)|(nik|ktp)|(npwp)|(bpjs)`)
	bankWords     = regexp.MustCompile(`(?i)(?:no(?:mor)?[ _]?rek(?:ening)?|norek|rekening|rek|bank|bca|bri|bni|mandiri|bsi|btn|cimb|niaga|permata|danamon|ocbc|panin|maybank|btpn|jago|seabank)`)
	// reference words label order, ticket and tracking numbers, which are as long
	// as a NIK and can pass its checks.
	referenceBefore = regexp.MustCompile(`(?i)\b(?:order|pesanan|transaksi|resi|invoice|tiket|booking|referensi|ref|tracking|faktur|tagihan|kode)[\s:#.\-]*(?:id|no|nomor|number)?[\s:#.\-]*$`)
	currency        = regexp.MustCompile(`(?i)(?:rp|idr)\.?\s*$`)
)

// Kinds are the groups of identityWords.
const (
	noKind = iota
	kindKK
	kindNIK
	kindNPWP
	kindBPJS
)

// wholeNumber reports whether a number stands alone, not inside a word or a
// longer dotted or dashed number.
func wholeNumber(text string, start, end int) bool {
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	joins := func(i int) bool { return i >= 0 && i < len(text) && (text[i] == '.' || text[i] == '-') }
	return !wordBefore(text, start) && !wordAfter(text, end) &&
		(!joins(start-1) || !digit(start-2)) && (!joins(end) || !digit(end+1))
}

// around returns the offsets of the context before and after a number. The
// context stops at another long number, as words beyond it belong to that one.
func around(text string, start, end int) (from, to int) {
	from = start
	for n := 0; n < contextWindow && from > 0; n++ {
		_, size := utf8.DecodeLastRuneInString(text[:from])
		from -= size
	}
	to = end
	for n := 0; n < contextWindow && to < len(text); n++ {
		_, size := utf8.DecodeRuneInString(text[to:])
		to += size
	}
	if all := longNumber.FindAllStringIndex(text[from:start], -1); all != nil {
		from += all[len(all)-1][1]
	}
	if m := longNumber.FindStringIndex(text[end:to]); m != nil {
		to = end + m[0]
	}
	return from, to
}

// isKeyword reports whether text[start:end] is a word of its own. An underscore
// separates words, as in the field name no_kk.
func isKeyword(text string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	after, _ := utf8.DecodeRuneInString(text[end:])
	return (start == 0 || !unicode.IsLetter(before)) && (end == len(text) || !unicode.IsLetter(after))
}

// keywords returns the matches of pattern in text[from:to] that are words.
func keywords(pattern *regexp.Regexp, text string, from, to int) [][]int {
	var out [][]int
	for _, m := range pattern.FindAllStringSubmatchIndex(text[from:to], -1) {
		if isKeyword(text, from+m[0], from+m[1]) {
			out = append(out, m)
		}
	}
	return out
}

// identityKind returns what the closest word says a number is. Words before the
// number count first.
func identityKind(text string, start, end int) int {
	from, to := around(text, start, end)
	found := keywords(identityWords, text, from, start)
	var m []int
	if len(found) > 0 {
		m = found[len(found)-1]
	} else if found = keywords(identityWords, text, end, to); len(found) > 0 {
		m = found[0]
	}
	for kind := kindKK; m != nil && kind <= kindBPJS; kind++ {
		if m[2*kind] >= 0 {
			return kind
		}
	}
	return noKind
}

// numbers returns the matches of pattern that stand alone and pass keep.
func numbers(text string, pattern *regexp.Regexp, score float64, keep func(start, end int) bool) []match {
	var out []match
	scan(text, pattern, func(start, end int) (int, bool) {
		if !wholeNumber(text, start, end) || !keep(start, end) {
			return 0, false
		}
		out = append(out, match{start, end, score})
		return end, true
	})
	return out
}

// validProvince reports whether a code belongs to a province: 11 to 19, 21,
// 31 to 36, 51 to 53, 61 to 65, 71 to 76, 81, 82 and 91 to 94.
func validProvince(code int) bool {
	switch tens := code / 10; tens {
	case 1:
		return code >= 11
	case 2:
		return code == 21
	case 3:
		return code >= 31 && code <= 36
	case 5:
		return code >= 51 && code <= 53
	case 6:
		return code >= 61 && code <= 65
	case 7:
		return code >= 71 && code <= 76
	case 8:
		return code == 81 || code == 82
	case 9:
		return code >= 91 && code <= 94
	}
	return false
}

// validNIK checks the province code and the birth date. Women have 40 added to
// the day.
func validNIK(number string) bool {
	d := digits(number)
	if len(d) != 16 {
		return false
	}
	field := func(i int) int {
		n, _ := strconv.Atoi(d[i : i+2])
		return n
	}
	province, day, month, year := field(0), field(6), field(8), field(10)
	if day > 40 {
		day -= 40
	}
	if !validProvince(province) || month < 1 || month > 12 || day < 1 {
		return false
	}
	days := [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[month-1]
	if month == 2 && year%4 == 0 {
		days = 29
	}
	return day <= days
}

func findNIKs(text string) []match {
	var out []match
	for _, m := range numbers(text, sixteenPattern, scoreNIK, func(start, end int) bool { return validNIK(text[start:end]) }) {
		switch identityKind(text, m.start, m.end) {
		case kindNIK:
			m.score = scoreNIKNear
		case noKind:
			// "Order ID 7123...": a label for another kind of number.
			from := max(m.start-30, 0)
			for from < m.start && !utf8.RuneStart(text[from]) {
				from++
			}
			if referenceBefore.MatchString(text[from:m.start]) {
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

// findNPWPs takes the punctuated 15 digit form as it is. Plain digits need the
// word NPWP, as 16 of them are shaped like a NIK.
func findNPWPs(text string) []match {
	formatted := numbers(text, npwpFormatted, scoreNPWP, func(int, int) bool { return true })
	if !mentions(text, "npwp") {
		return formatted
	}
	plain := numbers(text, npwpPlain, scoreNPWP, func(start, end int) bool {
		return identityKind(text, start, end) == kindNPWP
	})
	return addApart(formatted, plain)
}

func findKKs(text string) []match {
	if !mentions(text, "kk", "kartu") {
		return nil
	}
	return numbers(text, sixteenPattern, scoreKK, func(start, end int) bool {
		return identityKind(text, start, end) == kindKK
	})
}

func findBPJS(text string) []match {
	if !mentions(text, "bpjs") {
		return nil
	}
	return numbers(text, bpjsPattern, scoreBPJS, func(start, end int) bool {
		return identityKind(text, start, end) == kindBPJS
	})
}

func findBankAccounts(text string) []match {
	if !mentions(text, bankNames...) {
		return nil
	}
	return numbers(text, accountPattern, scoreBank, func(start, end int) bool {
		number := text[start:end]
		if n := len(digits(number)); n < 10 || n > 16 || thousandPattern.MatchString(number) {
			return false
		}
		from, to := around(text, start, end)
		if currency.MatchString(text[from:start]) {
			return false
		}
		return len(keywords(bankWords, text, from, start)) > 0 || len(keywords(bankWords, text, end, to)) > 0
	})
}

// bankNames holds a part of every word of bankWords.
var bankNames = strings.Fields("rek bank bca bri bni mandiri bsi btn cimb niaga permata danamon ocbc panin maybank btpn jago seabank")

// plateRegions are the region codes of Indonesian number plates.
var plateRegions = func() map[string]bool {
	out := map[string]bool{}
	for _, code := range strings.Fields(`A B D E F G H K L M N P R S T W Z AA AB AD AE AG BA BB BD BE BG BH BK
		BL BM BN BP DA DB DC DD DE DG DH DK DL DM DN DR DT DW EA EB ED KB KH KT KU PA PB`) {
		out[code] = true
	}
	return out
}()

func findPlates(text string) []match {
	var out []match
	scan(text, platePattern, func(start, end int) (int, bool) {
		m := platePattern.FindStringSubmatchIndex(text[start:end])
		if m == nil {
			return 0, false
		}
		region, number := text[start+m[2]:start+m[3]], text[start+m[6]:start+m[7]]
		spaced := m[5] > m[4] && m[9] > m[8]
		joined := m[5] == m[4] && m[9] == m[8]
		// Written together, short forms such as H2O are not plates.
		if !plateRegions[region] || (!spaced && (!joined || len(number) < 3)) || !wholeNumber(text, start, end) {
			return 0, false
		}
		out = append(out, match{start, end, scorePlate})
		return end, true
	})
	return out
}
