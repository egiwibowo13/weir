package privacy

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/quick"
	"time"
)

var (
	testSecret = []byte("test secret")
	tok        = NewTokenizer()
)

// whole marks all of value, which must be in text, as one detection.
func whole(text, kind, value string) Span {
	i := strings.Index(text, value)
	return Span{Type: kind, Start: i, End: i + len(value)}
}

func tokenOf(kind, value string, secret []byte) string {
	return tok.Tokenize(value, []Span{{Type: kind, End: len(value)}}, secret, Mapping{})
}

func TestTokenFormat(t *testing.T) {
	mac := hmac.New(sha256.New, testSecret)
	mac.Write([]byte("EMAIL\x00rina@contoh.co.id"))
	want := "<<EMAIL_" + hex.EncodeToString(mac.Sum(nil))[:8] + ">>"

	m := Mapping{}
	text := "Email Rina@Contoh.co.id now"
	got := tok.Tokenize(text, []Span{whole(text, "EMAIL", "Rina@Contoh.co.id")}, testSecret, m)
	if got != "Email "+want+" now" || m[want] != "Rina@Contoh.co.id" || len(m) != 1 {
		t.Errorf("%q, %v", got, m)
	}
	if tokenOf("EMAIL", "rina@contoh.co.id", []byte("other app")) == want {
		t.Error("the secret does not change the token")
	}
}

func TestNormalization(t *testing.T) {
	for kind, values := range map[string][]string{
		"EMAIL":       {"rina@contoh.co.id", " RINA@Contoh.co.id "},
		"PHONE":       {"081234567890", "0812 3456 7890", "+62 812-3456-7890", "62812.3456.7890", "0812\u00a03456\u200b7890"},
		"ID_NIK":      {"3171014101900001", "3171 0141 0190 0001", "3171.0141.0190.0001"},
		"ID_NPWP":     {"012345678901000", "01.234.567.8-901.000"},
		"PERSON":      {"Rina Wijaya", " rina  WIJAYA ", "Rina\nWijaya"},
		"ORG":         {"Acme Jaya", "acme  JAYA"},
		"ADDRESS":     {"Jl Melati 5", "jl  melati 5"},
		"IBAN":        {"GB82 WEST 1234 5698 7654 32", "gb82west12345698765432"},
		"CREDIT_CARD": {"4111 1111 1111 1111", "4111-1111-1111-1111"},
	} {
		want := tokenOf(kind, values[0], testSecret)
		for _, v := range values[1:] {
			if got := tokenOf(kind, v, testSecret); got != want {
				t.Errorf("%s %q has another token", kind, v)
			}
		}
	}
	for kind, values := range map[string][2]string{
		"SECRET_API_KEY": {"AbCd-1234-efgh", "abcd1234efgh"}, // secrets are exact
		"PHONE":          {"0812", "62812"},                  // pieces of numbers
		"ID_NIK":         {"12-34", "1234"},
	} {
		if tokenOf(kind, values[0], testSecret) == tokenOf(kind, values[1], testSecret) {
			t.Errorf("%s %q share a token", kind, values)
		}
	}
	if tokenOf("ID_NIK", "3171014101900001", testSecret) == tokenOf("ID_KK", "3171014101900001", testSecret) {
		t.Error("types share a token")
	}
}

func TestConsistentAcrossTurns(t *testing.T) {
	first, second := Mapping{}, Mapping{}
	a, b := "call 081234567890", "again: +62 812 3456 7890 and 081234567890"
	got := tok.Tokenize(a, []Span{whole(a, "PHONE", "081234567890")}, testSecret, first)
	token := strings.TrimPrefix(got, "call ")
	spans := []Span{whole(b, "PHONE", "+62 812 3456 7890"), whole(b, "PHONE", "081234567890")}
	got = tok.Tokenize(b, spans, testSecret, second)
	if got != "again: "+token+" and "+token || len(second) != 1 {
		t.Errorf("%q, %v", got, second)
	}
	// One token has one value: the way seen first.
	if back, _ := tok.Restore(got, second); back != "again: +62 812 3456 7890 and +62 812 3456 7890" {
		t.Errorf("%q", back)
	}
}

func TestTokenClash(t *testing.T) {
	seen := map[string]string{}
	var a, b string
	for i := 0; a == ""; i++ {
		v := "user" + strconv.Itoa(i) + "@x.io"
		token := tokenOf("EMAIL", v, testSecret)
		if other, ok := seen[token]; ok {
			a, b = other, v
		}
		seen[token] = v
	}
	m := Mapping{}
	text := a + " " + b + " " + b + " " + a
	var spans []Span
	at := 0
	for _, v := range strings.Fields(text) {
		spans = append(spans, Span{Type: "EMAIL", Start: at, End: at + len(v)})
		at += len(v) + 1
	}
	got := strings.Fields(tok.Tokenize(text, spans, testSecret, m))
	short, long := got[0], got[1]
	if got[2] != long || got[3] != short || len(m) != 2 || len(long) != len(short)+4 || !strings.HasPrefix(long, short[:len(short)-2]) {
		t.Errorf("%v, %v", got, m)
	}
	if back, _ := tok.Restore(strings.Join(got, " "), m); back != text {
		t.Errorf("%q", back)
	}
}

func TestMaskAndOverlap(t *testing.T) {
	text := "a rina@x.io b"
	if got := Mask(text, []Span{whole(text, "EMAIL", "rina@x.io")}); got != "a [EMAIL] b" {
		t.Errorf("%q", got)
	}
	spans := []Span{{Type: "B", Start: 2, End: 8}, {Type: "A", Start: 0, End: 4}, {Type: "C", Start: 3, End: 5}, {Type: "D", Start: 9, End: 99}}
	if got := Mask("0123456789X", spans); got != "[A][B]8[D]" {
		t.Errorf("%q", got)
	}
}

func TestHide(t *testing.T) {
	text := "mail rina@x.io tel 0812 3456 7890 ip 10.0.0.1"
	spans := []Span{
		whole(text, "EMAIL", "rina@x.io"),
		whole(text, "PHONE", "0812 3456 7890"),
		whole(text, "IP_ADDRESS", "10.0.0.1"),
	}
	how := func(kind string) string {
		switch kind {
		case "EMAIL":
			return HideTokenize
		case "PHONE":
			return HideMask
		}
		return ""
	}
	m := Mapping{}
	got := Hide(text, spans, how, []byte("secret"), m)
	if !strings.Contains(got, "[PHONE]") || !strings.Contains(got, "ip 10.0.0.1") || strings.Contains(got, "rina@x.io") || strings.Contains(got, "0812") {
		t.Errorf("%q", got)
	}
	if !strings.Contains(got, "<<EMAIL_") || len(m) != 1 {
		t.Errorf("%q, %d tokens", got, len(m))
	}
	if restored, _ := (tokenizer{}).Restore(got, m); !strings.Contains(restored, "rina@x.io") || !strings.Contains(restored, "[PHONE]") {
		t.Errorf("restored %q", restored)
	}
	if kept := Hide(text, spans, func(string) string { return "" }, nil, Mapping{}); kept != text {
		t.Errorf("nothing to hide: %q", kept)
	}
}

func TestMappingPrintsNoValues(t *testing.T) {
	m := Mapping{"<<EMAIL_2c91a0f3>>": "rina@x.io"}
	var log strings.Builder
	slog.New(slog.NewJSONHandler(&log, nil)).Info("request", "mapping", m)
	for _, printed := range []string{log.String(), fmt.Sprintf("%v %s", m, m)} {
		if strings.Contains(printed, "rina") || !strings.Contains(printed, "1 tokens") {
			t.Errorf("printed %q", printed)
		}
	}
}

func TestTolerantRestore(t *testing.T) {
	m := Mapping{"<<EMAIL_2c91a0f3>>": "rina@x.io", "<<CUSTOM_ID2_0123456789ab>>": "M-9"}
	for in, want := range map[string]string{
		"<<EMAIL_2c91a0f3>>":          "rina@x.io",
		"<<email_2C91A0F3>>":          "rina@x.io",
		"<EMAIL_2c91a0f3>":            "rina@x.io",
		"<<EMAIL_2c91a0f3>":           "rina@x.io",
		"<<<EMAIL_2c91a0f3>>>":        "<rina@x.io>",
		"<<CUSTOM_ID2_0123456789ab>>": "M-9",
		"EMAIL_2c91a0f3":              "EMAIL_2c91a0f3", // no delimiter
		"<br> x<y>":                   "<br> x<y>",
	} {
		if got, unresolved := tok.Restore(in, m); got != want || unresolved != nil {
			t.Errorf("%q: %q, %v", in, got, unresolved)
		}
	}
	in := "<<EMAIL_ffffffff>> <<EMAIL_ffffffff>> <<PHONE_2c91a0f3>>"
	got, unresolved := tok.Restore(in, m)
	if got != in || !slices.Equal(unresolved, []string{"<<EMAIL_ffffffff>>", "<<PHONE_2c91a0f3>>"}) {
		t.Errorf("%q, %v", got, unresolved)
	}
}

// TestManyUnknownTokens would take minutes if listing them were quadratic.
func TestManyUnknownTokens(t *testing.T) {
	var text strings.Builder
	for i := range 200_000 {
		fmt.Fprintf(&text, "<<EMAIL_%08x>>", i)
	}
	start := time.Now()
	_, unresolved := tok.Restore(text.String()+text.String(), Mapping{})
	_, streamed := stream(Mapping{}, text.String(), text.String())
	if len(unresolved) != 200_000 || len(streamed) != 200_000 || time.Since(start) > 30*time.Second {
		t.Errorf("%d and %d tokens in %v", len(unresolved), len(streamed), time.Since(start))
	}
}

func stream(m Mapping, chunks ...string) (string, []string) {
	r := NewStreamRestorer(m)
	var out strings.Builder
	for _, c := range chunks {
		out.WriteString(r.Write(c))
	}
	out.WriteString(r.Flush())
	return out.String(), r.Unresolved()
}

func TestStreamSplitTokens(t *testing.T) {
	m := Mapping{"<<EMAIL_2c91a0f3>>": "rina@x.io"}
	text := "é <<EMAIL_2c91a0f3>><EMAIL_2c91a0f3> a<b <<<EMAIL_2c91a0f3>>> <<EMAIL_ffffffff>> <<EMAIL_2c"
	want, unresolved := tok.Restore(text, m)
	// Every split into 2 and 3 chunks, then random ones into 4 and 5.
	for i := range len(text) + 1 {
		for j := i; j <= len(text); j++ {
			got, left := stream(m, text[:i], text[i:j], text[j:])
			if got != want || !slices.Equal(left, unresolved) {
				t.Fatalf("split at %d and %d: %q, %v", i, j, got, left)
			}
		}
	}
	for range 2000 {
		cuts := []int{0, len(text)}
		for range 3 + rand.IntN(2) {
			cuts = append(cuts, rand.IntN(len(text)+1))
		}
		slices.Sort(cuts)
		var chunks []string
		for k := 1; k < len(cuts); k++ {
			chunks = append(chunks, text[cuts[k-1]:cuts[k]])
		}
		if got, _ := stream(m, chunks...); got != want {
			t.Fatalf("chunks %q: %q", chunks, got)
		}
	}
}

func TestStreamHoldsOnlyPossibleTokens(t *testing.T) {
	r := NewStreamRestorer(Mapping{})
	for _, step := range [][2]string{{"a <", "a "}, {" b", "< b"}, {" <<EMA", " "}} {
		if got := r.Write(step[0]); got != step[1] {
			t.Errorf("after %q: %q", step[0], got)
		}
	}
	long := strings.Repeat("A", holdLimit)
	if got := r.Write(long); got != "<<EMA"+long {
		t.Errorf("held past the limit: %q", got)
	}

	token := "<<CUSTOM_" + strings.Repeat("LONG", 20) + "_2c91a0f3>>"
	if got, _ := stream(Mapping{token: "v"}, token[:len(token)-1], token[len(token)-1:]); got != "v" {
		t.Errorf("long token: %q", got)
	}
}

// TestRoundTrip is the property Restore(Tokenize(x)) == x. The values are
// picked from pieces that differ in more than how they are written.
func TestRoundTrip(t *testing.T) {
	pieces := []string{"rina@x.io", "budi@x.io", "0812 3456 7890", "081111111111", "Rina", "é世", " ", "<", ">", "<<", "a", "_", "\n", "3171014101900001"}
	types := []string{"EMAIL", "PHONE", "PERSON", "ID_NIK", "SECRET_API_KEY"}
	property := func(picks []uint16) bool {
		var text strings.Builder
		var spans []Span
		kinds := map[string]string{} // one type per value
		for _, p := range picks {
			piece := pieces[int(p)%len(pieces)]
			if len(piece) > 3 {
				if kinds[piece] == "" {
					kinds[piece] = types[int(p/256)%len(types)]
				}
				spans = append(spans, Span{Type: kinds[piece], Start: text.Len(), End: text.Len() + len(piece)})
			}
			text.WriteString(piece)
		}
		m := Mapping{}
		sent := tok.Tokenize(text.String(), spans, testSecret, m)
		for value := range kinds {
			if strings.Contains(sent, value) {
				return false
			}
		}
		back, _ := tok.Restore(sent, m)
		streamed, _ := stream(m, strings.SplitAfter(sent, "_")...)
		return back == text.String() && streamed == back
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
}

// TestTokenizeScan runs the tokenizer on what the engine finds.
func TestTokenizeScan(t *testing.T) {
	text := "Mail rina@contoh.co.id or call 0812-3456-7890, NIK 3171014101900001. https://x.io/a?token=abc123def456"
	found, err := NewEngine(builtin(), defaultTimeout).Scan(context.Background(), []string{text})
	if err != nil {
		t.Fatal(err)
	}
	m := Mapping{}
	sent := tok.Tokenize(text, found.Texts[0], testSecret, m)
	for _, value := range []string{"rina@contoh.co.id", "0812-3456-7890", "3171014101900001", "abc123def456"} {
		if strings.Contains(sent, value) {
			t.Errorf("a value was not tokenized in %q", sent)
		}
	}
	if back, unresolved := tok.Restore(sent, m); back != text || unresolved != nil {
		t.Errorf("%q, %v", back, unresolved)
	}
}
