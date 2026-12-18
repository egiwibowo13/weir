package main

import (
	"encoding/base64"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/egiwibowo13/weir/pkg/privacy"
)

// Every value here is made up. Secrets are built when the program runs, so the
// repository holds nothing that looks like a credential.

// sample is one text and the values in it that should be found.
type sample struct {
	text  string
	truth []privacy.Span
}

type generator struct{ r *rand.Rand }

func newGenerator(seed uint64) generator { return generator{rand.New(rand.NewPCG(seed, seed))} }

func (g generator) pick(options ...string) string { return options[g.r.IntN(len(options))] }

func (g generator) from(alphabet string, n int) string {
	out := make([]byte, n)
	for i := range out {
		out[i] = alphabet[g.r.IntN(len(alphabet))]
	}
	return string(out)
}

func (g generator) digits(n int) string { return g.from("0123456789", n) }

const (
	lower = "abcdefghijklmnopqrstuvwxyz"
	upper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	alnum = lower + upper + "0123456789"
)

var (
	firstNames = []string{"Rina", "Budi", "Siti", "Agus", "Dewi", "Andi", "Fitri", "Hendra", "Putri", "Rizky", "Wahyu", "Lestari", "Bambang", "Indah", "Yoga", "Maya"}
	lastNames  = []string{"Wijaya", "Santoso", "Nurhaliza", "Saputra", "Lestari", "Hidayat", "Pratama", "Siregar", "Nasution", "Kusuma", "Simanjuntak", "Maharani"}
	streets    = []string{"Melati", "Sudirman", "Gatot Subroto", "Diponegoro", "Kenanga", "Ahmad Yani", "Merdeka", "Cendrawasih", "Imam Bonjol", "Pahlawan"}
	cities     = []string{"Jakarta Selatan", "Bandung", "Surabaya", "Medan", "Semarang", "Yogyakarta", "Makassar", "Denpasar", "Malang", "Bogor"}
	provinces  = []int{11, 12, 13, 14, 15, 16, 17, 18, 19, 21, 31, 32, 33, 34, 35, 36, 51, 52, 53, 61, 62, 63, 64, 65, 71, 72, 73, 74, 75, 76, 81, 82, 91, 94}
)

// grouped splits value into groups of the given sizes.
func grouped(value, separator string, sizes ...int) string {
	var parts []string
	for _, size := range sizes {
		parts, value = append(parts, value[:size]), value[size:]
	}
	return strings.Join(parts, separator)
}

func (g generator) email() string {
	name := strings.ToLower(g.pick(firstNames...)) + g.pick(".", "_", "") + strings.ToLower(g.pick(lastNames...))
	if g.r.IntN(3) == 0 {
		name += g.digits(2)
	}
	return name + "@" + g.pick("contoh.co.id", "example.com", "mail.example.org", "perusahaan.id")
}

func (g generator) phone() string {
	if g.r.IntN(5) == 0 { // landline
		area := g.pick("021", "022", "031", "061", "024")
		return g.pick("("+area+") ", area+"-") + "5" + g.digits(3) + g.pick("", " ", "-") + g.digits(4)
	}
	number := "8" + g.pick("11", "12", "13", "21", "52", "56", "77", "95") + g.digits(8)
	separator := g.pick("", " ", "-")
	return g.pick("0", "+62 ", "62") + grouped(number, separator, 3, 4, 4)
}

func (g generator) nik() string {
	day := 1 + g.r.IntN(28)
	if g.r.IntN(2) == 0 {
		day += 40 // women
	}
	return fmt.Sprintf("%02d%s%s%02d%02d%02d%04d", provinces[g.r.IntN(len(provinces))],
		g.from("17", 1)+g.digits(1), "0"+g.from("123456789", 1), day, 1+g.r.IntN(12), g.r.IntN(100), 1+g.r.IntN(9998))
}

func (g generator) npwpDotted() string {
	d := g.digits(15)
	return d[:2] + "." + d[2:5] + "." + d[5:8] + "." + d[8:9] + "-" + d[9:12] + "." + d[12:]
}

// luhn appends the check digit of a card number.
func luhn(number string) string {
	sum := 0
	for i := range len(number) {
		d := int(number[len(number)-1-i] - '0')
		if i%2 == 0 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return number + strconv.Itoa((10-sum%10)%10)
}

func (g generator) card() string {
	number := luhn(g.pick("4", "51", "52", "53", "54", "55"))
	number = luhn(number[:len(number)-1] + g.digits(16-len(number)))
	return grouped(number, g.pick("", " ", "-"), 4, 4, 4, 4)
}

func (g generator) iban() string {
	country, account := "DE", g.digits(18)
	if g.r.IntN(2) == 0 {
		country, account = "GB", "WEST"+g.digits(14)
	}
	// The check digits make the rearranged number equal 1 modulo 97.
	rest := 0
	for _, c := range account + country + "00" {
		value := int(c - '0')
		if c >= 'A' {
			value = int(c-'A') + 10
			rest = (rest*100 + value) % 97
			continue
		}
		rest = (rest*10 + value) % 97
	}
	iban := fmt.Sprintf("%s%02d%s", country, 98-rest, account)
	if g.r.IntN(2) == 0 {
		return iban
	}
	return grouped(iban, " ", 4, 4, 4, 4, 4, len(iban)-20)
}

func (g generator) ip() string {
	if g.r.IntN(4) == 0 {
		return fmt.Sprintf("2001:db8:%x::%x", g.r.IntN(65535), 1+g.r.IntN(65535))
	}
	return fmt.Sprintf("%d.%d.%d.%d", 1+g.r.IntN(223), g.r.IntN(256), g.r.IntN(256), 1+g.r.IntN(254))
}

func (g generator) tokenURL() string {
	return "https://" + g.pick("app.example.com", "files.contoh.co.id", "api.example.org") + "/" + g.from(lower, 6) +
		"?" + g.pick("token", "key", "sig", "secret") + "=" + g.from(alnum, 24)
}

func (g generator) apiKey() string {
	switch g.r.IntN(5) {
	case 0:
		return "AKIA" + g.from(upper+"234567", 16)
	case 1:
		return "ghp_" + g.from(alnum, 36)
	case 2:
		return "sk-proj-" + g.from(alnum, 48)
	case 3:
		return "sk-ant-api03-" + g.from(alnum, 80)
	}
	return "xoxb-" + g.digits(12) + "-" + g.digits(12) + "-" + g.from(alnum, 24)
}

func (g generator) jwt() string {
	encode := base64.RawURLEncoding.EncodeToString
	payload := fmt.Sprintf(`{"sub":"%s","exp":%s}`, g.digits(8), g.digits(10))
	return encode([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + encode([]byte(payload)) + "." + g.from(alnum, 43)
}

// privateKey builds a PEM block. Its marker is put together here.
func (g generator) privateKey() string {
	label := g.pick("", "RSA ", "EC ", "OPENSSH ") + "PRIVATE " + "KEY-----"
	body := g.from(alnum+"+/", 64) + "\n" + g.from(alnum+"+/", 64) + "\n" + g.from(alnum, 40) + "=="
	return "-----BEGIN " + label + "\n" + body + "\n-----END " + label
}

func (g generator) database() string {
	return g.pick("postgres", "mysql", "mongodb", "redis") + "://" + g.from(lower, 6) + ":" + g.from(alnum, 16) +
		"@db.internal:5432/" + g.from(lower, 5)
}

func (g generator) plate() string {
	return g.pick("B", "D", "F", "L", "N", "AB", "AD", "BK", "DK", "KT") + " " +
		g.from("123456789", 1) + g.digits(g.r.IntN(4)) + " " + g.from(upper, 1+g.r.IntN(3))
}

func (g generator) person() string {
	name := g.pick(firstNames...) + " " + g.pick(lastNames...)
	if g.r.IntN(5) == 0 {
		return strings.ToLower(name)
	}
	return name
}

func (g generator) address() string {
	street := g.pick("Jalan", "Jl.", "Jl", "jl.") + " " + g.pick(streets...)
	no := strconv.Itoa(1 + g.r.IntN(200))
	city := g.pick(cities...)
	switch g.r.IntN(7) {
	case 3:
		return street + " " + no + ", " + city
	case 4:
		return street + " Kav. " + no + ", " + city
	case 5:
		return street + " No. " + no + " " + city + " " + g.from("123456789", 1) + g.digits(4)
	case 0:
		return street + " No. " + no + " RT " + g.from("123456789", 2) + "/RW " + g.from("123456789", 2) + ", " + city
	case 1:
		return street + " no " + no + ", Kelurahan " + g.pick(streets...) + ", Kecamatan " + g.pick(streets...) + ", " + city + " " + g.from("123456789", 1) + g.digits(4)
	case 2:
		return "Gang " + g.pick(streets...) + " No." + no + g.pick("", "A", "B") + ", " + city
	}
	return street + " No. " + no + ", " + city
}

// kind is one detector with the values and sentences that test it. {} marks
// the place of the value.
type kind struct {
	name      string
	value     func(generator) string
	templates []string
}

var kinds = []kind{
	{"EMAIL", generator.email, []string{"Email saya {} ya.", "Please send the report to {} today", "kontak: {}", "<{}> belum membalas"}},
	{"PHONE", generator.phone, []string{"Hubungi saya di {}.", "No HP: {}", "WhatsApp {} setelah jam 5", "Call me at {} tomorrow"}},
	{"CREDIT_CARD", generator.card, []string{"Kartu kredit saya {} kena tagihan ganda.", "card number {}", "Bayar pakai {} ya", "CC: {}, exp 04/29"}},
	{"IBAN", generator.iban, []string{"Transfer to IBAN {} please.", "rekening luar negeri {}", "IBAN: {}"}},
	{"IP_ADDRESS", generator.ip, []string{"Server di {} tidak merespons.", "Request from {} was blocked", "ip={}"}},
	{"URL_WITH_TOKEN", generator.tokenURL, []string{"Unduh di {} sebelum besok.", "Reset link: {}", "buka {}"}},
	{"SECRET_API_KEY", generator.apiKey, []string{"Kenapa key {} ditolak?", "export API_KEY={}", "our token is {} and it fails", "nilai {} ditolak server"}},
	{"PRIVATE_KEY", generator.privateKey, []string{"Kenapa ini ditolak?\n{}", "{}", "file id_rsa berisi:\n{}\ntolong cek"}},
	{"JWT", generator.jwt, []string{"Authorization: Bearer {}", "token ini kadaluarsa: {}", "decode {} please"}},
	{"DB_CONNECTION", generator.database, []string{"DATABASE_URL={}", "koneksi gagal ke {}", "why does {} time out?"}},
	{"ID_NIK", func(g generator) string {
		n := g.nik()
		if g.r.IntN(4) == 0 {
			return grouped(n, " ", 4, 4, 4, 4)
		}
		return n
	}, []string{"NIK saya {}.", "KTP: {}", "nomor induk kependudukan {} atas nama pemohon", "Data peserta {} sudah diverifikasi."}},
	{"ID_NPWP", func(g generator) string {
		if g.r.IntN(2) == 0 {
			return g.npwpDotted()
		}
		return g.digits(15 + g.r.IntN(2))
	}, []string{"NPWP saya {}.", "NPWP: {}", "mohon cek npwp {} untuk faktur"}},
	{"ID_KK", generator.nik, []string{"Nomor KK {}.", "No. KK: {}", "kartu keluarga saya {}"}},
	{"ID_BPJS", func(g generator) string { return "000" + g.digits(10) }, []string{"Nomor BPJS {}.", "BPJS Kesehatan: {}", "kartu bpjs saya {} tidak aktif"}},
	{"ID_BANK_ACCOUNT", func(g generator) string { return g.from("123456789", 1) + g.digits(9+g.r.IntN(6)) },
		[]string{"Rekening BCA {} a.n. saya.", "transfer ke BRI {}", "no rek Mandiri: {}", "rekening BNI saya {}"}},
	{"ID_PLATE", generator.plate, []string{"Mobil dengan plat {} parkir di lobi.", "nopol {}", "kendaraan {} sudah keluar"}},
	{"PERSON", generator.person, []string{"Klaim atas nama {} sudah disetujui.", "Saya sudah bicara dengan {} kemarin.", "Please call {} about the claim.", "Nasabah {} mengajukan keluhan.", "{} belum mengirim berkas.", "atas nama: {}", "Halo Pak {}, apa kabar?"}},
	{"ADDRESS", generator.address, []string{"Saya tinggal di {}.", "Kirim dokumen ke {}", "alamat: {}"}},
}

// negatives are sentences with nothing to find. Several hold numbers and codes
// that look like the data above.
func (g generator) negative() string {
	templates := []func() string{
		func() string { return "Nomor pesanan " + "99" + g.digits(14) + " sedang dikirim." },
		func() string { return "Invoice INV-2026-" + g.digits(6) + " jatuh tempo 14/12/2026." },
		func() string {
			return "Total tagihan Rp" + strconv.Itoa(1+g.r.IntN(9)) + "." + g.digits(3) + "." + g.digits(3) + ",00"
		},
		func() string { return "Commit " + g.from("0123456789abcdef", 40) + " memperbaiki bug itu." },
		func() string {
			return "Request id " + g.from("0123456789abcdef", 8) + "-" + g.from("0123456789abcdef", 4) + "-4" + g.from("0123456789abcdef", 3) + "-a" + g.from("0123456789abcdef", 3) + "-" + g.from("0123456789abcdef", 12)
		},
		func() string {
			return "Upgrade ke versi " + g.digits(1) + "." + g.digits(2) + "." + g.digits(1) + " minggu depan."
		},
		func() string { return "Timestamp 17" + g.digits(11) + " tercatat di log." },
		func() string { return "Stok barang SKU-" + g.digits(8) + " tinggal " + g.digits(3) + " unit." },
		func() string {
			return "Rapat jam 09.00 sampai 11.30 di ruang " + g.from(upper, 1) + g.digits(2) + "."
		},
		func() string {
			return "Target penjualan " + g.digits(2) + " persen pada kuartal " + g.from("1234", 1) + "."
		},
		func() string {
			return "Resi pengiriman " + g.from(upper, 2) + g.digits(10) + " belum diperbarui."
		},
		func() string { return "Please summarize the quarterly report and list the top three risks." },
		func() string { return "Bagaimana cara reset password akun saya?" },
		func() string { return "Kode pos " + g.digits(5) + " termasuk wilayah mana?" },
	}
	return templates[g.r.IntN(len(templates))]()
}

// positives returns n samples of one kind.
func (g generator) positives(k kind, n int) []sample {
	out := make([]sample, n)
	for i := range out {
		before, after, _ := strings.Cut(k.templates[i%len(k.templates)], "{}")
		value := k.value(g)
		out[i] = sample{
			text:  before + value + after,
			truth: []privacy.Span{{Type: k.name, Start: len(before), End: len(before) + len(value)}},
		}
	}
	return out
}

// phoneLists are sentences with several spaced numbers in a row, which must
// not be read as one card number.
func (g generator) phoneLists(n int) []sample {
	out := make([]sample, n)
	for i := range out {
		text := g.pick("Daftar nomor telepon: ", "Kontak darurat ", "HP: ")
		var truth []privacy.Span
		for range 3 {
			number := "08" + g.pick("11", "12", "52", "77") + " " + g.digits(4) + " " + g.digits(4)
			truth = append(truth, privacy.Span{Type: "PHONE", Start: len(text), End: len(text) + len(number)})
			text += number + " "
		}
		out[i] = sample{text: text, truth: truth}
	}
	return out
}
