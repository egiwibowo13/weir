package detectors

import "testing"

func TestIsCommon(t *testing.T) {
	for word, want := range map[string]bool{
		"bagaimana":   true,
		"dibayarkan":  true, // di + bayar + kan
		"pembayaran":  true,
		"pengiriman":  true,
		"mengirimkan": true,
		"kenapa":      true,
		"dimas":       false, // di + mas, but mas is too short a base
		"fransiskus":  false,
		"zulkarnain":  false,
		"bernadus":    false,
		"permata":     false,
		"":            false,
	} {
		if got := isCommon(word); got != want {
			t.Errorf("isCommon(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestColonLabelNames(t *testing.T) {
	for _, tc := range []struct {
		text string
		want string // empty: no name
	}{
		{"nama: budi santoso", "budi santoso"},
		{"nama: zulkarnain qomar", "zulkarnain qomar"},
		{"Nama : siti aminah, alamat", "siti aminah"},
		{"nama: tidak ada", ""},
		{"nama produk ini bagus", ""},
		{"mohon cek nama lengkap", ""},
	} {
		got := findPeople(tc.text)
		switch {
		case tc.want == "" && len(got) != 0:
			t.Errorf("%q: found %q", tc.text, tc.text[got[0].start:got[0].end])
		case tc.want != "" && (len(got) != 1 || tc.text[got[0].start:got[0].end] != tc.want):
			t.Errorf("%q: got %v, want %q", tc.text, got, tc.want)
		}
	}
}
