package detectors

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// All values are made up. Card and IBAN numbers are public test numbers.
type table struct {
	found []struct{ text, want string }
	none  []string
}

type hit = struct{ text, want string }

var tables = map[string]table{
	"EMAIL": {
		found: []hit{
			{"budi@contoh.co.id", "budi@contoh.co.id"},
			{"Email saya siti.aminah@gmail.com ya", "siti.aminah@gmail.com"},
			{"Kirim ke andi+tagihan@perusahaan.id.", "andi+tagihan@perusahaan.id"},
			{"hubungi (dewi_lestari@yahoo.co.id)", "dewi_lestari@yahoo.co.id"},
			{`alamat 'rudi@contoh.com' sudah benar`, "rudi@contoh.com"},
			{"<a href=mailto:cs@toko.example>", "cs@toko.example"},
			{"email=agus@contoh.net", "agus@contoh.net"},
			{"Surel: PT.MAJU@Contoh.CO.ID", "PT.MAJU@Contoh.CO.ID"},
			{"o'brien@example.org menulis", "o'brien@example.org"},
			{"user%sales@sub.domain.example.com,", "user%sales@sub.domain.example.com"},
		},
		none: []string{
			"harga 10@5000 per buah", "@budi tolong cek", "pakai @types/node", "admin@localhost",
			"nama@", "@contoh.com", "versi paket@1.2.3", "a..b@contoh.com", "budi.@contoh.com",
			"email saya budi at contoh dot com", "x@y.z",
		},
	},
	"PHONE": {
		found: []hit{
			{"nomor saya 081234567890", "081234567890"},
			{"WA 0812-3456-7890 ya", "0812-3456-7890"},
			{"hp: 0812 3456 7890.", "0812 3456 7890"},
			{"telepon +62 812 3456 7890", "+62 812 3456 7890"},
			{"+6281234567890", "+6281234567890"},
			{"hubungi 6281234567890 segera", "6281234567890"},
			{"kantor (021) 555-1234", "(021) 555-1234"},
			{"telp 021-5551234", "021-5551234"},
			{"US office +1 (415) 555-2671", "+1 (415) 555-2671"},
			{"London +44 20 7946 0958", "+44 20 7946 0958"},
			{"081234567890 2 kali dihubungi", "081234567890"},
			{"nomor 081234567890 100 ribu", "081234567890"},
		},
		none: []string{
			"total Rp 1.250.000", "tanggal 2026-12-13", "kode pos 40115", "pesanan INV-081234567890",
			"ID3171234567890123", "nomor 3171234567890123", "0000 1111", "0812345", "+1 23",
			"suhu +25 derajat", "versi 10.0.19041", "angka 0812345678901234567",
		},
	},
	"CREDIT_CARD": {
		found: []hit{
			{"4111111111111111", "4111111111111111"},
			{"kartu 4111 1111 1111 1111 exp 12/28", "4111 1111 1111 1111"},
			{"CC: 4111-1111-1111-1111.", "4111-1111-1111-1111"},
			{"mastercard 5555555555554444", "5555555555554444"},
			{"amex 378282246310005 ya", "378282246310005"},
			{"6011111111111117", "6011111111111117"},
			{"visa lama 4222222222222", "4222222222222"},
			{"3530111333300000", "3530111333300000"},
			{"nomor 4111111111111111 12 bulan", "4111111111111111"},
			{"(2223003122003222)", "2223003122003222"},
		},
		none: []string{
			"4111111111111112", "1234567812345678", "0000000000000000", "411111111111",
			"41111111111111111111111", "ref4111111111111111", "4111111111111111abc",
			"+6281234567890", "6281234567890", "Rp 1.000.000.000.000", "tanggal 2026-12-13 10:30",
		},
	},
	"IBAN": {
		found: []hit{
			{"GB82WEST12345698765432", "GB82WEST12345698765432"},
			{"IBAN GB82 WEST 1234 5698 7654 32 atas nama Budi", "GB82 WEST 1234 5698 7654 32"},
			{"transfer ke DE89370400440532013000.", "DE89370400440532013000"},
			{"FR1420041010050500013M02606", "FR1420041010050500013M02606"},
			{"NL91ABNA0417164300", "NL91ABNA0417164300"},
			{"BE68 5390 0754 7034", "BE68 5390 0754 7034"},
			{"CH9300762011623852957", "CH9300762011623852957"},
			{"SA0380000000608010167519", "SA0380000000608010167519"},
			{"ES9121000418450200051332 BCA", "ES9121000418450200051332"},
			{"rekening: IT60X0542811101000000123456", "IT60X0542811101000000123456"},
		},
		none: []string{
			"GB82WEST12345698765433", "DE00370400440532013000", "gb82west12345698765432", "GB82",
			"XGB82WEST12345698765432", "GB82WEST12345698765432X", "kode AB12CD34", "ID12345678901234567",
			"PLAT B 1234 XYZ", "NOMOR PESANAN AB1234567890123",
		},
	},
	"IP_ADDRESS": {
		found: []hit{
			{"192.168.1.1", "192.168.1.1"},
			{"server di 10.0.0.5.", "10.0.0.5"},
			{"alamat IP 8.8.8.8, port 53", "8.8.8.8"},
			{"http://172.16.0.10:8080/x", "172.16.0.10"},
			{"2001:db8::1", "2001:db8::1"},
			{"loopback ::1 saja", "::1"},
			{"fe80::1ff:fe23:4567:890a aktif", "fe80::1ff:fe23:4567:890a"},
			{"IP: 2001:0db8:85a3:0000:0000:8a2e:0370:7334.", "2001:0db8:85a3:0000:0000:8a2e:0370:7334"},
			{"::ffff:192.0.2.1", "::ffff:192.0.2.1"},
			{"prefix 2001:db8:: dipakai", "2001:db8::"},
		},
		none: []string{
			"256.1.1.1", "1.2.3", "versi 1.2.3.4.5", "pukul 10:30:45", "rasio 1:2:3", "std::vector",
			"v192.168.1.1", "harga 1.250.000", "tanda :: saja", "MAC 00:1A:2B:3C:4D:5E", "01.02.2026",
		},
	},
	"URL_WITH_TOKEN": {
		found: []hit{
			{"https://api.contoh.id/v1?token=abc123", "https://api.contoh.id/v1?token=abc123"},
			{"buka http://x.id/reset?user=1&key=K9 sekarang", "http://x.id/reset?user=1&key=K9"},
			{"unduh https://s3.example.com/f?X-Amz-Signature=deadbeef.", "https://s3.example.com/f?X-Amz-Signature=deadbeef"},
			{"(https://x.id/cb#access_token=xyz)", "https://x.id/cb#access_token=xyz"},
			{"wss://x.id/ws?apikey=1", "wss://x.id/ws?apikey=1"},
			{"https://x.id/?client_secret=s3", "https://x.id/?client_secret=s3"},
			{"https://x.id/?api_key=a&lang=id", "https://x.id/?api_key=a&lang=id"},
			{"https://blob.example.net/c?sv=1&sig=Ab%3D", "https://blob.example.net/c?sv=1&sig=Ab%3D"},
			{"HTTPS://X.ID/?TOKEN=1", "HTTPS://X.ID/?TOKEN=1"},
			{"link: <https://x.id/?sessionToken=1>", "https://x.id/?sessionToken=1"},
		},
		none: []string{
			"https://contoh.id", "https://contoh.id/token/abc", "https://x.id/?page=2", "https://x.id/?token=",
			"https://x.id/?monkey=1", "https://x.id/?design=2", "https://x.id/?keyword=sepatu",
			"token=abc tanpa url", "https://x.id/#bagian-2", "cari ?key=1 di dokumen", "https://x.id/?q=token",
		},
	},
	"PERSON": {
		found: []hit{
			{"Klaim atas nama Teguh Wibisono disetujui.", "Teguh Wibisono"},
			{"surat a.n. kartika permata", "kartika permata"},
			{"Nama: Zulaikha Qotrunnada", "Zulaikha Qotrunnada"},
			{"nama saya galih, mau tanya", "galih"},
			{"Pak Darmawan minta dihubungi.", "Darmawan"},
			{"kami sudah telepon Ibu Ratna Sari kemarin", "Ratna Sari"},
			{"Nasabah Indah Nasution mengajukan keluhan.", "Indah Nasution"},
			{"Saya bicara dengan Dewi Lestari kemarin.", "Dewi Lestari"},
			{"budi santoso belum membalas", "budi santoso"},
			{"Dear Michael Tan, your request", "Michael Tan"},
			{"Penerima manfaat: Anak Agung Rai", "Anak Agung Rai"},
		},
		none: []string{
			"Terima kasih atas bantuannya.", "Nama pengguna atau kata sandi salah.", "Bagaimana cara reset akun saya?",
			"Surat Perjanjian Kerja Sama", "Kantor Pusat Jakarta tutup.", "Mohon cek status pengajuan saya.",
			"Bapak dan ibu sekalian, selamat datang.", "Quarterly Report Summary", "Pasien sedang menunggu di ruang dua.",
			"Kartu BPJS saya tidak aktif.", "atas nama perusahaan kami", "nama domain sudah aktif",
		},
	},
	"ADDRESS": {
		found: []hit{
			{"tinggal di Jalan Melati No. 12, Bandung.", "Jalan Melati No. 12, Bandung"},
			{"Jl. Gatot Subroto No.45, Jakarta Selatan ya", "Jl. Gatot Subroto No.45, Jakarta Selatan"},
			{"kirim ke jl kenanga no 7", "jl kenanga no 7"},
			{"Jl Merdeka No. 3 RT 02/RW 05, Kel. Sukamaju, Depok", "Jl Merdeka No. 3 RT 02/RW 05, Kel. Sukamaju, Depok"},
			{"Jln. Pemuda nomor 8, Kecamatan Rungkut, Kota Surabaya 60293 ya", "Jln. Pemuda nomor 8, Kecamatan Rungkut, Kota Surabaya 60293"},
			{"Gg. Mawar III No. 7B, Antapani, Bandung", "Gg. Mawar III No. 7B, Antapani, Bandung"},
			{"Perumahan Griya Asri Blok C2 No. 5, Bekasi", "Perumahan Griya Asri Blok C2 No. 5, Bekasi"},
			{"Komplek Permata Blok A-10", "Komplek Permata Blok A-10"},
			{"Jalan Raya Bogor KM 30 No. 2, Depok 16451.", "Jalan Raya Bogor KM 30 No. 2, Depok 16451"},
			{"alamat: Jl. H. Agus Salim No. 21/A", "Jl. H. Agus Salim No. 21/A"},
			{"Jalan Diponegoro RT 1 RW 2", "Jalan Diponegoro RT 1 RW 2"},
			{"di Jalan Melati 12, Bandung ya", "Jalan Melati 12, Bandung"},
			{"Jl. Sudirman Kav. 52-53, Jakarta", "Jl. Sudirman Kav. 52-53, Jakarta"},
			{"Jl. Melati No. 12 Bandung 40123", "Jl. Melati No. 12 Bandung 40123"},
			{"jl melati no 3, depok", "jl melati no 3, depok"},
		},
		none: []string{
			"Jalan tol menuju bandara ditutup.", "jalan keluar dari masalah ini", "Kami jalan bareng nomor satu di pasar.",
			"gang motor meresahkan warga", "Perumahan subsidi makin diminati.", "No. 12 ada di lantai dua",
			"Kota Bandung sangat sejuk.", "RT 02 mengadakan rapat", "kompleks sekali masalahnya",
			"Jl. tidak bisa dilewati hari ini", "Blok C2 sudah penuh", "gangguan nomor 5 di server",
			"jalankan perintah no 1", "Jalan sehat 5 km",
		},
	},
}

func allDetectors() []Detector {
	return slices.Concat(Global(), Indonesia(), Secrets(), Dictionaries())
}

func TestDetectors(t *testing.T) {
	all := allDetectors()
	if len(all) != len(tables) {
		t.Fatalf("%d detectors, %d tables", len(all), len(tables))
	}
	for _, d := range all {
		t.Run(d.ID(), func(t *testing.T) {
			table := tables[d.ID()]
			wantPack := PackGlobal
			switch {
			case strings.HasPrefix(d.ID(), "ID_") || d.ID() == "PERSON" || d.ID() == "ADDRESS":
				wantPack = PackIndonesia
			case slices.ContainsFunc(Secrets(), func(s Detector) bool { return s.ID() == d.ID() }):
				wantPack = PackSecrets
			}
			if d.Pack() != wantPack || len(table.found) < 10 || len(table.none) < 10 {
				t.Fatalf("pack %s, %d positive, %d negative", d.Pack(), len(table.found), len(table.none))
			}
			scan := func(text string) []string {
				spans, err := d.Detect(context.Background(), text)
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, s := range spans {
					if s.Type != d.ID() || s.Score <= 0 || s.Score > 1 {
						t.Errorf("span %+v", s)
					}
					got = append(got, text[s.Start:s.End])
				}
				return got
			}
			for _, c := range table.found {
				if got := scan(c.text); !slices.Equal(got, []string{c.want}) {
					t.Errorf("%q: got %q, want %q", c.text, got, c.want)
				}
			}
			for _, text := range table.none {
				if got := scan(text); len(got) != 0 {
					t.Errorf("%q: got %q, want nothing", text, got)
				}
			}
		})
	}
}

func TestSeveralAndMultibyte(t *testing.T) {
	text := "Héllo — email a@b.co dan c@d.co, telp 081234567890 / 0813-1111-2222"
	var got []string
	for _, d := range Global() {
		spans, err := d.Detect(context.Background(), text)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range spans {
			got = append(got, text[s.Start:s.End])
		}
	}
	want := "a@b.co,c@d.co,081234567890,0813-1111-2222"
	if strings.Join(got, ",") != want {
		t.Errorf("got %q", got)
	}
}

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"0812-3456-7890": "+6281234567890", "+62 812 3456 7890": "+6281234567890",
		"6281234567890": "+6281234567890", "(021) 555-1234": "+62215551234", "+1 (415) 555-2671": "+14155552671",
	} {
		if got := NormalizePhone(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Global()[0].Detect(ctx, "a@b.co"); err == nil {
		t.Error("no error")
	}
}

// Detectors must never panic or report offsets outside the text.
func FuzzDetect(f *testing.F) {
	for _, table := range tables {
		for _, c := range table.found {
			f.Add(c.text)
		}
		for _, text := range table.none {
			f.Add(text)
		}
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, d := range allDetectors() {
			spans, err := d.Detect(context.Background(), text)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range spans {
				if s.Start < 0 || s.End > len(text) || s.Start >= s.End {
					t.Fatalf("%s: %+v in %d bytes", d.ID(), s, len(text))
				}
			}
		}
	})
}
