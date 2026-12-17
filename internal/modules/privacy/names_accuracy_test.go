package privacy

import (
	"slices"
	"testing"
)

// T22c: labelled names in lower case are found, and everyday sentences are not
// taken for names. All values are made up.
func TestLowerCaseLabelledNames(t *testing.T) {
	for text, want := range map[string]string{
		"nama: zulkarnain qomar":                         "PERSON=zulkarnain qomar",
		"Nama: budi santoso":                             "PERSON=budi santoso",
		"mohon proses, nama : siti aminah, terima kasih": "PERSON=siti aminah",
	} {
		if got := found(t, text); !slices.Contains(got, want) {
			t.Errorf("%q: %v, want %s", text, got, want)
		}
	}
}

func TestEverydaySentencesAreNoNames(t *testing.T) {
	for _, text := range []string{
		"Bagaimana cara mengubah kata sandi akun saya?",
		"Kenapa pembayaran saya ditolak berulang kali?",
		"Tolong jelaskan perbedaan antara kedua paket layanan ini.",
		"Apakah pengiriman dilakukan setiap hari kerja?",
		"Sistem sedang dalam pemeliharaan sampai besok pagi.",
		"Nomor antrean Anda G-601.",
		"Order ID 7103572205166477 belum dibayar.",
		"Please explain how to reset the password.",
	} {
		if got := found(t, text); len(got) != 0 {
			t.Errorf("%q: %v", text, got)
		}
	}
}
