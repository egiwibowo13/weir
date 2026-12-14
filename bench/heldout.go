package main

import (
	"strconv"
	"strings"
)

// The held out set was written before the detectors of plan T22b were tuned,
// with other names, streets and sentences. Do not tune a detector on its
// misses: read only its numbers.

const (
	heldOutSeed      = 977
	heldOutPerType   = 400
	heldOutNegatives = 2000
)

var (
	heldFirst  = []string{"Kartika", "Dimas", "Ratna", "Fajar", "Anisa", "Galih", "Melati", "Surya", "Nadia", "Teguh", "Wulan", "Arif", "Citra", "Bayu", "Intan", "Reza", "Ayu", "Joko", "Salsabila", "Gunawan"}
	heldLast   = []string{"Permata", "Nugroho", "Anggraini", "Setiawan", "Rahmawati", "Firmansyah", "Puspitasari", "Kurniawan", "Handayani", "Wibisono", "Utami", "Sitompul", "Harahap", "Tanjung"}
	heldStreet = []string{"Anggrek", "Veteran", "Kartini", "Pemuda", "Cempaka", "Hasanuddin", "Kapten Tendean", "Raya Bogor", "Mangga Dua", "Sisingamangaraja"}
	heldArea   = []string{"Sukamaju", "Cibubur", "Tegalsari", "Panakkukang", "Lowokwaru", "Rungkut", "Antapani", "Medan Baru"}
	heldCity   = []string{"Depok", "Bekasi", "Surakarta", "Palembang", "Balikpapan", "Manado", "Padang", "Tangerang Selatan", "Pekanbaru", "Cirebon"}
)

func (g generator) heldName() string {
	name := g.pick(heldFirst...) + " " + g.pick(heldLast...)
	if g.r.IntN(4) == 0 {
		return strings.ToLower(name)
	}
	return name
}

func (g generator) heldAddress() string {
	no := strconv.Itoa(1 + g.r.IntN(150))
	street := g.pick("Jalan ", "Jl. ", "Jl ", "Jln. ") + g.pick(heldStreet...)
	city := g.pick(heldCity...)
	switch g.r.IntN(5) {
	case 0:
		return street + " No. " + no + ", " + city
	case 1:
		return street + " No." + no + " RT 0" + g.from("123456789", 1) + "/RW 0" + g.from("123456789", 1) + ", Kel. " + g.pick(heldArea...) + ", " + city
	case 2:
		return street + " nomor " + no + ", Kecamatan " + g.pick(heldArea...) + ", Kota " + city + " " + g.from("123456789", 1) + g.digits(4)
	case 3:
		return "Gg. " + g.pick(heldStreet...) + " " + g.pick("I", "II", "III") + " No. " + no + g.pick("", "A", "B") + ", " + g.pick(heldArea...) + ", " + city
	}
	return "Perumahan " + g.pick(heldStreet...) + " Indah Blok " + g.from("ABCDEF", 1) + g.from("123456789", 1) + " No. " + no + ", " + city
}

func (g generator) heldNegative() string {
	templates := []func() string{
		func() string { return "Mohon bantu cek status pengajuan saya yang kemarin." },
		func() string { return "Sistem akan diperbarui pada hari Sabtu malam." },
		func() string { return "Terima kasih, laporan bulanan sudah kami terima dengan baik." },
		func() string { return "Berapa biaya pengiriman ke luar pulau untuk paket besar?" },
		func() string { return "Tolong buatkan ringkasan rapat dalam tiga poin." },
		func() string { return "Kenapa aplikasi sering keluar sendiri setelah diperbarui?" },
		func() string { return "Pembayaran gagal dengan kode error E" + g.digits(4) + "." },
		func() string {
			return "Jalan tol menuju bandara ditutup sementara karena perbaikan."
		},
		func() string { return "Nomor antrean Anda " + g.from(upper, 1) + "-" + g.digits(3) + "." },
		func() string { return "Kode transaksi " + "17" + g.digits(11) + " berstatus sukses." },
		func() string { return "Order ID " + g.from("789", 1) + g.digits(15) + " belum dibayar." },
		func() string { return "Produk ini bergaransi resmi selama dua belas bulan." },
		func() string { return "Explain how to configure the reverse proxy for this service." },
		func() string { return "Silakan unggah dokumen dalam format PDF, maksimal lima halaman." },
		func() string { return "Gaji dibayarkan setiap tanggal dua puluh lima." },
		func() string { return "Apakah kantor buka pada hari libur nasional?" },
	}
	return templates[g.r.IntN(len(templates))]()
}

var heldKinds = []kind{
	{"PERSON", generator.heldName, []string{
		"{} belum mengirim dokumennya.", "Surat kuasa diberikan kepada {} kemarin sore.", "Pak {} minta dihubungi kembali.",
		"Yang bertanda tangan di bawah ini, nama: {}", "tolong update data {} di sistem", "Kami sudah menelepon Ibu {} dua kali.",
		"Penerima manfaat: {}", "Dear {}, your request has been approved.",
	}},
	{"ADDRESS", generator.heldAddress, []string{
		"Rumah saya ada di {}.", "Paket dikirim ke {} besok", "domisili: {}", "Alamat penagihan {} sudah benar.",
	}},
}

// heldOut builds the held out set.
func heldOut() []sample {
	g := newGenerator(heldOutSeed)
	var samples []sample
	for _, k := range heldKinds {
		made := g.positives(k, heldOutPerType)
		samples = append(samples, made...)
	}
	for range heldOutNegatives {
		samples = append(samples, sample{text: g.heldNegative()})
	}
	return samples
}

// unknownNames are names that the name list of the detectors does not hold, so
// that the recall of names does not rest on the list.
func unknownNames() []sample {
	first := []string{"Zulaikha", "Yosafat", "Qonita", "Fransiskus", "Meiliana", "Kevin", "Stefanny", "Dzaky", "Oktovianus", "Philipus"}
	last := []string{"Qomarudin", "Tumbelaka", "Wairisal", "Lumbantoruan", "Onggowijoyo", "Kalalo", "Rumahorbo", "Talahatu"}
	var templates []string
	for _, k := range kinds {
		if k.name == "PERSON" {
			templates = append(templates, k.templates...)
		}
	}
	templates = append(templates, heldKinds[0].templates...)
	name := func(g generator) string { return g.pick(first...) + " " + g.pick(last...) }
	return newGenerator(heldOutSeed).positives(kind{"PERSON", name, templates}, heldOutPerType)
}
