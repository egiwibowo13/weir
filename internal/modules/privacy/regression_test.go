package privacy

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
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
		"qty 2 " + card:                         {"CREDIT_CARD=" + card},
		"tgl 2026 " + card:                      {"CREDIT_CARD=" + card},
		"1. Budi 2 5500 0000 0000 0004":         {"CREDIT_CARD=5500 0000 0000 0004"},
		card + " " + card:                       {"CREDIT_CARD=" + card, "CREDIT_CARD=" + card},
		iban1 + " " + iban2:                     {"IBAN=" + iban1, "IBAN=" + iban2},
		"GB82 WEST 1234 5698 7654 32 " + iban2:  {"IBAN=GB82 WEST 1234 5698 7654 32", "IBAN=" + iban2},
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
