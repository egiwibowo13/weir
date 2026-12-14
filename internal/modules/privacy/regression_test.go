package privacy

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// found lists what a scan reports for one text, as "TYPE=value". Nested
// findings carry a leading "+".
func found(t *testing.T, text string) []string {
	t.Helper()
	got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
	if err != nil || len(got.Failed) != 0 {
		t.Fatal(got.Failed, err)
	}
	var out []string
	for _, s := range got.Texts[0] {
		out = append(out, s.Type+"="+text[s.Start:s.End])
	}
	for _, s := range got.Nested[0] {
		out = append(out, "+"+s.Type+"="+text[s.Start:s.End])
	}
	return out
}

// None of these numbers is shaped like a NIK, unlike the usual 4111 test card.
const (
	card  = "5500000000000004"
	iban1 = "GB82WEST12345698765432"
	iban2 = "DE89370400440532013000"
)

var skKey = "sk-" + "proj-Ab3dEf6hIj9kLm2nOp5qRs8t"

func TestNeighboursDoNotHideValues(t *testing.T) {
	for text, want := range map[string][]string{
		"qty 2 " + card:                        {"CREDIT_CARD=" + card},
		"tgl 2026 " + card:                     {"CREDIT_CARD=" + card},
		"1. Budi 2 5500 0000 0000 0004":        {"CREDIT_CARD=5500 0000 0000 0004"},
		card + " " + card:                      {"CREDIT_CARD=" + card, "CREDIT_CARD=" + card},
		iban1 + " " + iban2:                    {"IBAN=" + iban1, "IBAN=" + iban2},
		"GB82 WEST 1234 5698 7654 32 " + iban2: {"IBAN=GB82 WEST 1234 5698 7654 32", "IBAN=" + iban2},
		// A candidate with a wrong checksum does not hide the IBAN after it.
		"GB00 WEST 1234 5698 7654 32 " + iban2:  {"IBAN=" + iban2},
		"GB00WEST12345698765432 " + iban2:       {"IBAN=" + iban2},
		"DE00370400440532013000 " + iban1:       {"IBAN=" + iban1},
		"risk-" + skKey:                         {"SECRET_API_KEY=" + skKey},
		"0 081234567890":                        {"PHONE=081234567890"},
		"NIK 1234 3174 0101 0190 0001":          {"ID_NIK=3174 0101 0190 0001"},
		"NO 12 B 1234 XY":                       {"ID_PLATE=B 1234 XY"},
		"nomor 12 081234567890 081298765432 ok": {"PHONE=081234567890", "PHONE=081298765432"},
	} {
		if got := found(t, text); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

// A finding that loses to another of the same extent still counts.
func TestEqualExtentIsReported(t *testing.T) {
	for text, want := range map[string]string{
		"halo kk, kartu " + card:                            "CREDIT_CARD",
		"KTP sudah, kartu kredit 4111111111111111":          "CREDIT_CARD",
		"NPWP menyusul, kartu 4111111111111111":             "CREDIT_CARD",
		"token john.doe99@example.com":                      "EMAIL",
		"https://admin:s3cretpw@db.example.com/x?token=abc": "DB_CONNECTION",
	} {
		got := found(t, text)
		if !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(strings.TrimPrefix(s, "+"), want+"=") }) {
			t.Errorf("%q: %v lacks %s", text, got, want)
		}
	}
}

func TestSecretValuesAreWhole(t *testing.T) {
	for text, value := range map[string]string{
		"password: Xk9#mQ2v(Lp8zR4t":                    "Xk9#mQ2v(Lp8zR4t",
		"password: Ab1?kd9Lm2pQx":                       "Ab1?kd9Lm2pQx",
		"DB_PASSWORD=Sup3rS3cr3t:Pa55w0rd99":            "Sup3rS3cr3t:Pa55w0rd99",
		"password: abc123,def456ghi789":                 "abc123,def456ghi789",
		`password: "Zx9q Lm3vTr8kPa"`:                   "Zx9q Lm3vTr8kPa",
		`{\"password\": \"Zx9qLm3vTr8kPa\"}`:            "Zx9qLm3vTr8kPa",
		`{"token":"Zx9qLm3vTr8kPa","a":1}`:              "Zx9qLm3vTr8kPa",
		"Authorization: Basic dXNlcjpwYXNzd29yZDEyMw==": "dXNlcjpwYXNzd29yZDEyMw==",
		"url ?api_key=Zx9qLm3vTr8kPa&lang=id":           "Zx9qLm3vTr8kPa",
		"(password: Zx9qLm3vTr8kPa), lalu":              "Zx9qLm3vTr8kPa",
		"kata sandi: Rahasia2026x; jangan disebar":      "Rahasia2026x",
	} {
		if got := found(t, text); !slices.Equal(got, []string{"SECRET_API_KEY=" + value}) {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestFormattingDoesNotHideValues(t *testing.T) {
	nbsp := "5500\u00a00000\u00a00000\u00a00004"
	for text, want := range map[string][]string{
		"_budi@example.com_":             {"EMAIL=_budi@example.com"},
		"联系budi@example.com吧":            {"EMAIL=budi@example.com"},
		"andré.silva@exämple.com":        {"EMAIL=andré.silva@exämple.com"},
		"hp_081234567890":                {"PHONE=081234567890"},
		"nik_3174010101900001":           {"ID_NIK=3174010101900001"},
		"kartu " + nbsp + " ya":          {"CREDIT_CARD=" + nbsp},
		"hp 0812\u20133456\u20137890":    {"PHONE=0812\u20133456\u20137890"},
		"é bu\u200bdi@exa\u00admple.com": {"EMAIL=bu\u200bdi@exa\u00admple.com"},
		"hp\u00a0081234567890\u200b ya":  {"PHONE=081234567890"},
	} {
		got := found(t, text)
		// A value found before "\u200b" may include it.
		if len(got) == 1 {
			got[0] = strings.TrimSuffix(got[0], "\u200b")
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// Searching again after a rejected match must stay linear.
func TestRejectedMatchesStayLinear(t *testing.T) {
	for name, unit := range map[string]string{
		"digits": "1 ", "run": "1", "dashes": "1-", "keys": "risk-", "phones": "0812 ", "ibans": "AB12 ",
		"plates": "A 1 ", "names": "password ", "quotes": `password: "`,
	} {
		text := strings.Repeat(unit, (2<<20)/len(unit))
		start := time.Now()
		got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
		if err != nil || len(got.Failed) != 0 {
			t.Errorf("%s: failed %v %v after %v", name, got.Failed, err, time.Since(start))
		}
		t.Logf("%s 2MB: %v", name, time.Since(start).Round(time.Millisecond))
	}
}

// An invisible character may be all that separates a label from its value.
func TestInvisibleCharactersAsSeparators(t *testing.T) {
	aws := "AKIA" + "IOSFODNN7EXAMPLE"
	for text, want := range map[string]string{
		"kartu\u200b" + card:        "CREDIT_CARD=" + card,
		"hp\u200b081234567890":      "PHONE=081234567890",
		"Budi\u200b081234567890":    "PHONE=081234567890",
		"NIK\u00ad3174010101900001": "ID_NIK=3174010101900001",
		"key\u200b" + skKey:         "SECRET_API_KEY=" + skKey,
		"key\u200b" + aws:           "SECRET_API_KEY=" + aws,
	} {
		if got := found(t, text); !slices.Contains(got, want) {
			t.Errorf("%q: %q lacks %s", text, got, want)
		}
	}
}

// uncoveredDigits returns the digits of text[from:] that no span covers.
func uncoveredDigits(t *testing.T, svc Service, text string, from int) string {
	t.Helper()
	got, err := svc.Scan(context.Background(), []string{text})
	if err != nil || len(got.Failed) != 0 {
		t.Fatal(got.Failed, err)
	}
	var open []byte
	for i := from; i < len(text); i++ {
		covered := slices.ContainsFunc(got.Texts[0], func(s Span) bool { return s.Start <= i && i < s.End })
		if !covered && text[i] >= '0' && text[i] <= '9' {
			open = append(open, text[i])
		}
	}
	return string(open)
}

// Numbers next to numbers form windows that pass for something else. Whatever
// wins, every digit of a phone or card must stay covered.
func TestEveryDigitIsCovered(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	group := func(n int) string {
		out := make([]byte, n)
		for i := range out {
			out[i] = byte('0' + random.IntN(10))
		}
		return string(out)
	}
	phone := func() string { return "08" + group(2) + " " + group(4) + " " + group(4) }
	spacedCard := func() string {
		number := []byte("5" + group(15))
		for check := byte('0'); check <= '9'; check++ {
			number[15] = check
			sum := 0
			for i := range 16 {
				n := int(number[15-i] - '0')
				if i%2 == 1 {
					if n *= 2; n > 9 {
						n -= 9
					}
				}
				sum += n
			}
			if sum%10 == 0 {
				break
			}
		}
		s := string(number)
		return s[:4] + " " + s[4:8] + " " + s[8:12] + " " + s[12:]
	}
	svc := New(Deps{}).Service()
	for range 2000 {
		for _, c := range []struct{ prefix, value string }{
			{"hp ", phone() + " " + phone()},
			{"rek ", phone() + " " + phone() + " " + phone()},
			{"qty " + group(1) + " ", spacedCard()},
			{"tgl " + group(4) + " ", spacedCard()},
		} {
			if open := uncoveredDigits(t, svc, c.prefix+c.value, len(c.prefix)); open != "" {
				t.Fatalf("%q leaves %s", c.prefix+c.value, open)
			}
		}
	}
}

func TestLongAndJoinedSecrets(t *testing.T) {
	aws := "AKIA" + "IOSFODNN7EXAMPLE"
	long := strings.Repeat("Zx9qLm3vTr8kPa", 70)
	for text, value := range map[string]string{
		"token=" + long:                                    long,
		`password: "` + long + `" ok`:                      long,
		"token=abc123def456," + aws:                        "abc123def456," + aws,
		"password: Zx9qLm3vTr8kPa," + aws:                  "Zx9qLm3vTr8kPa," + aws,
		"password: " + aws + ":wJalr9XUtn":                 aws + ":wJalr9XUtn",
		`{"password":"ab\"cd1234XYZ99"}`:                   `ab\"cd1234XYZ99`,
		"token: ab1cd2ef3" + strings.Repeat("\u4e2d", 300): "ab1cd2ef3",
	} {
		if got := found(t, text); !slices.Equal(got, []string{"SECRET_API_KEY=" + value}) {
			t.Errorf("%.60q: %.80q", text, got)
		}
	}
	// A long value without spaces in another script stays valid UTF 8.
	for _, s := range found(t, "token=a1b2c3d4"+strings.Repeat("é", 600)) {
		if !utf8.ValidString(s) {
			t.Error("a span cuts a character")
		}
	}
	for _, text := range []string{
		`Set the password "at least 8 characters" now`,
		`the token "item 1 of the list" is shown`,
		`secret "we meet at 10 tomorrow"`,
		`password is "lupa lagi 2 kali"`,
	} {
		if got := found(t, text); len(got) != 0 {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// Trimming what follows a long value must stay linear, or a row of brackets
// would switch off secret detection for the whole request.
func TestLongValueWithTrailingPunctuation(t *testing.T) {
	value := strings.Repeat("aZ3kP9qL", 70)
	for _, mark := range []string{")", "]", "}", ".", ","} {
		text := "password=" + value + strings.Repeat(mark, 4<<20) + " token=Qw8eRt5yUi2oPa"
		got := found(t, text)
		if len(got) != 2 || got[0] != "SECRET_API_KEY="+value || got[1] != "SECRET_API_KEY=Qw8eRt5yUi2oPa" {
			t.Errorf("%s: %d findings", mark, len(got))
		}
	}
	// Punctuation at the edge of the first look does not end the value.
	long := value[:505] + "......." + value
	if got := found(t, "token="+long); !slices.Equal(got, []string{"SECRET_API_KEY=" + long}) {
		t.Errorf("%d findings", len(got))
	}
}

// A name after a comma in an address is a person, a street named after one is
// not (plan 8.2 depends on it).
func TestNamesAroundAddresses(t *testing.T) {
	for text, want := range map[string]bool{
		"Kirim ke Jl. Melati No. 5, Budi Santoso":                  true,
		"Kirim ke Jl. Melati No. 5, Pak Darmawan":                  true,
		"Kirim ke Jl. Melati No. 5, Bogor":                         false,
		"Jl. Melati No. 5, Penerima Budi Santoso, HP 081234567890": true,
		"Jl. Melati No. 5, Kepada Budi Santoso":                    true,
		"Jl. Melati No. 5, Kecamatan Gatot Subroto":                false,
		"Kirim ke Jl. Budi Santoso No. 5":                          false,
		"email budi.santoso@x.io":                                  false,
	} {
		got, err := New(Deps{}).Service().Scan(context.Background(), []string{text})
		if err != nil {
			t.Fatal(err)
		}
		person := slices.ContainsFunc(slices.Concat(got.Texts[0], got.Nested[0]), func(s Span) bool { return s.Type == "PERSON" })
		if person != want {
			t.Errorf("%q: %v %v", text, got.Texts[0], got.Nested[0])
		}
	}
}

// Lalu, Dana, Dua and Lima are not common words, as Lalu also starts names. At
// the start of a sentence, before other capitalized words, they are no name.
func TestCapitalizedWordsAreNotNames(t *testing.T) {
	for _, text := range []string{
		"Lalu kirim berkas ke kantor.",
		"Lalu Kirim berkas ke kantor.",
		"Dana Pensiun Nasional naik tahun ini.",
		"Dana Darurat Keluarga harus disiapkan.",
		"Dua Minggu lagi rapat dimulai.",
		"Lima Hari Kerja dalam seminggu.",
	} {
		if got := found(t, text); len(got) != 0 {
			t.Errorf("%q: %v", text, got)
		}
	}
	// With a known name the whole run is covered, which hides the name too.
	if got := found(t, "Lalu Ahmad Fauzi datang besok."); !slices.Equal(got, []string{"PERSON=Lalu Ahmad Fauzi"}) {
		t.Errorf("%v", got)
	}
}
