package detectors

import (
	"context"
	"maps"
	"testing"
)

// All numbers are made up.
func init() { maps.Copy(tables, indonesiaTables) }

var indonesiaTables = map[string]table{
	"ID_NIK": {
		found: []hit{
			{"NIK 3171231505900001", "3171231505900001"},
			{"NIK perempuan 3171235505900002 ya", "3171235505900002"}, // day 15 + 40
			{"KTP: 1101017112800003.", "1101017112800003"},            // day 31 + 40
			{"9471012902000004", "9471012902000004"},                  // 29 February 2000
			{"nik saya 3273 0112 0395 0005", "3273 0112 0395 0005"},
			{"3273-0112-0395-0006", "3273-0112-0395-0006"},
			{"327301 120395 0007 terdaftar", "327301 120395 0007"},
			{`{"nik":"5171014107900008"}`, "5171014107900008"}, // day 1 + 40
			{"data (6101012802010009)", "6101012802010009"},
			{"Nomor induk 1271013101750010, Medan", "1271013101750010"},
		},
		none: []string{
			"1071231505900001", "9571231505900001", // province 10 and 95
			"3171230005900001", "3171233205900001", "3171237205900001", // day 0, 32, 32 + 40
			"3171231513900001", "3171231500900001", // month 13 and 0
			"3171232902010001", "3171233104900001", // no 29 February 2001, no 31 April
			"317123150590000", "31712315059000011", "A3171231505900001", "1.3171231505900001",
		},
	},
	"ID_NPWP": {
		found: []hit{
			{"09.254.294.3-407.000", "09.254.294.3-407.000"},
			{"NPWP: 01.855.081.4-412.000.", "01.855.081.4-412.000"},
			{"npwp 092542943407000", "092542943407000"},
			{"NPWP 0925429434070001 aktif", "0925429434070001"},
			{"NPWP saya 3171231505900001", "3171231505900001"},
			{"092542943407000 (NPWP)", "092542943407000"},
			{`"npwp":"092542943407000"`, "092542943407000"},
			{"no_npwp=092542943407000", "092542943407000"},
			{"KTP ada, NPWP 092542943407000", "092542943407000"},
			{"Nomor Pokok Wajib Pajak (NPWP): 09.254.294.3-407.000", "09.254.294.3-407.000"},
		},
		none: []string{
			"092542943407000", "0925429434070001", "NPWP 09254294340700", "NPWP 09254294340700012",
			"9.254.294.3-407.000", "09.254.294.3.407.000", "NIK 3171231505900001", "NPWPX 092542943407000",
			"npwp belum ada", "NPWP sudah dikirim, total yang harus dibayar bulan ini adalah 092542943407000",
		},
	},
	"ID_KK": {
		found: []hit{
			{"KK 3171231505900001", "3171231505900001"},
			{"No KK: 3171232001100002", "3171232001100002"},
			{"nomor kartu keluarga 3273011203950003", "3273011203950003"},
			{"Kartu Keluarga saya 3273 0112 0395 0004", "3273 0112 0395 0004"},
			{"3171231505900005 (KK)", "3171231505900005"},
			{`{"no_kk":"3171231505900006"}`, "3171231505900006"},
			{"NoKK=3171231505900007", "3171231505900007"},
			{"NIK 3171231505900001, KK 3171231505900008", "3171231505900008"},
			{"KK: 3171231505900009, NIK: 3273011203950001", "3171231505900009"},
			{"kk hilang, nomornya 1234567890123456", "1234567890123456"},
		},
		none: []string{
			"3171231505900001", "nomor 3171231505900001", "akk 3171231505900001", "KKN 3171231505900001",
			"KK saya hilang, NIK 3171231505900001", "NPWP 3171231505900001", "KK 317123150590000",
			"KK " + "ini kalimat yang sangat panjang sekali dan tidak menyebut apa apa 3171231505900001",
			"kartu kredit 3171231505900001", "kk belum ada",
		},
	},
	"ID_BPJS": {
		found: []hit{
			{"BPJS 0001234567890", "0001234567890"},
			{"nomor BPJS Kesehatan: 0002345678901.", "0002345678901"},
			{"no bpjs saya 0003456789012 ya", "0003456789012"},
			{"0004567890123 (BPJS)", "0004567890123"},
			{`{"bpjs_number":"0005678901234"}`, "0005678901234"},
			{"Peserta BPJS dengan nomor 1234567890123", "1234567890123"},
			{"BPJS: 0812345678901", "0812345678901"},
			{"kartu bpjs 0006789012345 aktif", "0006789012345"},
			{"NIK 3171231505900001 dan BPJS 0007890123456", "0007890123456"},
			{"BPJS-0009012345678 sudah benar", "0009012345678"},
		},
		none: []string{
			"0001234567890", "nomor 0001234567890", "BPJS 000123456789", "BPJS 00012345678901",
			"XBPJS 0001234567890", "BPJSTK 0001234567890", "NIK 0001234567890", "bpjs belum dibayar",
			"BPJS dibayar lewat loket yang ada di lantai dua gedung utama, ref 0001234567890",
			"iuran BPJS Rp 150.000",
		},
	},
	"ID_BANK_ACCOUNT": {
		found: []hit{
			{"rekening 1234567890", "1234567890"},
			{"no rek BCA 0123456789 a/n Budi", "0123456789"},
			{"transfer ke Mandiri 1370012345678", "1370012345678"},
			{"BNI 009-1234-5678", "009-1234-5678"},
			{"norek 7012345678 (BSI)", "7012345678"},
			{"1234567890 rekening saya", "1234567890"},
			{`{"no_rekening":"1234567890123456"}`, "1234567890123456"},
			{"Bank Permata 4123456789012", "4123456789012"},
			{"nomor rekening: 123.456.7890", "123.456.7890"},
			{"CIMB Niaga 800123456700.", "800123456700"},
		},
		none: []string{
			"1234567890", "pesanan 1234567890", "rekening 123456789", "rekening 12345678901234567",
			"transfer bank Rp 1500000000", "tagihan bank IDR 1500000000", "saldo bank 1.500.000.000",
			"embrio 1234567890", "bankir 1234567890", "BCA versi 10.0.1", "bank tutup tanggal 2026-12-13",
		},
	},
	"ID_PLATE": {
		found: []hit{
			{"B 1234 XYZ", "B 1234 XYZ"},
			{"mobil dengan plat D 4567 AB parkir", "D 4567 AB"},
			{"motor AB 1234 CD.", "AB 1234 CD"},
			{"nopol: L 1 A", "L 1 A"},
			{"BK-4321-XY", "BK-4321-XY"},
			{"B1234XYZ", "B1234XYZ"},
			{"DK 888 KK", "DK 888 KK"},
			{"(F 1010 ZZ)", "F 1010 ZZ"},
			{"kendaraan H 9999 QW hilang", "H 9999 QW"},
			{"PA 12 B", "PA 12 B"},
		},
		none: []string{
			"b 1234 xyz", "C 1234 AB", "XX 1234 AB", "B 0123 XY", "B 12345 XY", "B 1234 WXYZ",
			"H2O", "A4 paper", "B 1234", "1234 XYZ", "UU 12 TH 2024", "PT 100 M", "IB 1234 XY", "B1234 XY",
		},
	},
}

// What the NER service takes for a name is often a label or an amount. A real
// name must never be lost in trimming it.
func TestTrimEntity(t *testing.T) {
	for _, tt := range []struct{ kind, value, want string }{
		{"ORG", "NPWP", ""},
		{"PERSON", "akun", ""},
		{"ORG", "Rp3.633.684,00", ""},
		{"ADDRESS", "Rp3.633.684,00", ""},
		{"PERSON", "a07fc3c80aa3da1c", ""},
		{"ADDRESS", "API_KEY", ""},
		{"PERSON", "Zulkarnain", "Zulkarnain"},
		{"PERSON", "BUDI", "BUDI"},
		{"PERSON", "Tim Howard", "Tim Howard"},
		{"PERSON", "Ada Lovelace", "Ada Lovelace"},
		{"PERSON", "Le Thi An", "Le Thi An"},
		{"PERSON", "__Budi Santoso__", "Budi Santoso"},
		{"PERSON", "Budi_Santoso", "Budi_Santoso"},
		{"PERSON", "Budi Santoso 081234567890", "Budi Santoso"},
		{"PERSON", "Pak Zulkarnain", "Zulkarnain"},
		{"ADDRESS", "Jalan Melati", "Jalan Melati"},
		{"ADDRESS", "Kebayoran Baru 12", "Kebayoran Baru 12"},
		{"ADDRESS", "Kebayoran Baru", "Kebayoran Baru"},
		{"ADDRESS", "Denpasar", "Denpasar"},
		{"PERSON", "Dana Scott", "Dana Scott"},
		{"PERSON", "Dua Lipa", "Dua Lipa"},
		{"PERSON", "Lalu Muhammad Zohri", "Lalu Muhammad Zohri"},
		{"PERSON", "Ganda Sitorus", "Ganda Sitorus"},
		{"PERSON", "Sim Wong", "Sim Wong"},
		{"PERSON", "G", ""},
		{"ADDRESS", "M-213", ""},
		{"PERSON", "Balikpapan", ""},
		{"PERSON", "sendiri", ""},
		{"PERSON", "Dibayarkan", ""},
		{"PERSON", "Li Na", "Li Na"},
		{"PERSON", "Dimas", "Dimas"},
	} {
		from, to, ok := trimEntity(tt.kind, tt.value)
		got := ""
		if ok {
			got = tt.value[from:to]
		}
		if got != tt.want {
			t.Errorf("%s %q: %q, want %q", tt.kind, tt.value, got, tt.want)
		}
	}
}

// Numbers next to a word for a card count, whatever issuer they look like.
func TestCardsOutsideIssuerRanges(t *testing.T) {
	find := detector{"CREDIT_CARD", PackGlobal, findCards}
	for text, want := range map[string]int{
		"card_number: 1234567812345670":          1,
		"nomor_kartu: 1234567812345670":          1,
		"cardNumber: 1234567812345670":           1,
		"paymentCard 1234567812345670":           1,
		"1234567812345670 itu kartu saya":        1,
		"kartunya 1234567812345670":              1,
		"2200 0000 0000 0004":                    1, // Mir
		"pesanan 1234567812345670 sudah dikirim": 0,
		"discard 1234567812345670":               0,
	} {
		spans, err := find.Detect(context.Background(), text)
		if err != nil || len(spans) != want {
			t.Errorf("%q: %v, %v", text, spans, err)
		}
	}
}
