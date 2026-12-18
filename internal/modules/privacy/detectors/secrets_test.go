package detectors

import (
	"context"
	"encoding/base64"
	"maps"
	"strings"
	"testing"

	"github.com/egiwibowo13/weir/detectors/packs"
)

func init() { maps.Copy(tables, secretTables()) }

// The keys are fake. They are put together here so that secret scanners do not
// take this file for a leak.
func secretTables() map[string]table {
	random := "4fQz8Lm2Xc7Vb1Nk9Rt5Wy3Hj6Pd0SaEg4fQz8Lm2Xc7Vb1Nk9Rt5Wy3Hj6Pd0Sa"
	b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	jwt := func(header string) string { return b64(header) + "." + b64(`{"sub":"1"}`) + ".sig_Na-1" }
	pem := func(kind, body string) string {
		return "-----BEGIN " + kind + "PRIVATE KEY-----\n" + body + "\n-----END " + kind + "PRIVATE KEY-----"
	}
	found := func(pairs ...string) []hit {
		var out []hit
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, hit{strings.ReplaceAll(pairs[i], "@@", pairs[i+1]), pairs[i+1]})
		}
		return out
	}

	aws := "AKIA" + "Q7ZD3XBN5TLMP2RV"
	gh := "ghp_" + random[:36]
	openai := "sk-" + "proj-" + random[:40]
	anthropic := "sk-" + "ant-api03-" + random[:40]
	slack := "xoxb-" + "123456789012-" + random[:20]
	stripe := "sk_" + "live_" + random[:24]
	google := "AIza" + random[:35]
	weir := "wr_" + "live_" + random[:32]
	rsa := pem("RSA ", "MIIEowIBAAKCAQEA0fake\nZm9vYmFy")
	cut := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANfake"

	return map[string]table{
		"SECRET_API_KEY": {
			found: found(
				"kunci AWS @@ bocor", aws, "token GitHub: @@.", gh, "OPENAI_API_KEY=@@", openai,
				"pakai @@ ya", anthropic, `{"slack":"@@"}`, slack, "stripe @@", stripe, "google=@@&x=1", google,
				"Authorization: Bearer @@", random[:30], "DB_PASSWORD=@@", "S3cr3t-Pa55!", `"client_secret": "@@"`, random[:24],
				"kata sandi adalah @@", "Rahasia2026x", "Weir key @@", weir, "password: @@", "P@ssw0rd!",
			),
			none: []string{
				"commit 9fceb02d0ae598e95dc970b74767f19372d61af8", "git rev 1a2b3c4d",
				"secret commit 9fceb02 sudah di push", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4",
				"token: 4096", "max_tokens=4096", "password: rahasia", "password=aaaaaaaa1111", "api_key=$OPENAI_API_KEY",
				"api_key: xxxxxxxx1234", "tokenizer versi2abc123def", "sk-ini-adalah-nama-kelas-css-panjang",
				"id " + "AKIA" + "SHORT", "lupa password, tolong reset", "uuid 550e8400-e29b-41d4-a716-446655440000",
			},
		},
		"PRIVATE_KEY": {
			found: found(
				"@@", rsa, "ini kuncinya:\n@@\nterima kasih", pem("", "MIIfake"), "@@", pem("EC ", "MHQfake"),
				"@@", pem("OPENSSH ", "b3Blfake"), "@@", pem("ENCRYPTED ", "MIIfake"), "@@", pem("DSA ", "MIIfake"),
				`{"key":"@@"}`, pem("", `\nMIIfake\n`), "key=@@ selesai", rsa, "> @@", rsa, "terpotong: @@", cut,
			),
			none: []string{
				"-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----", "-----BEGIN CERTIFICATE-----", "private key",
				"BEGIN PRIVATE KEY", "----BEGIN PRIVATE KEY----", "-----BEGIN private key-----", "kunci pribadi saya hilang",
				"-----END PRIVATE KEY-----", "-----BEGIN PGP MESSAGE-----", "PRIVATE_KEY=",
			},
		},
		"JWT": {
			found: found(
				"@@", jwt(`{"alg":"HS256"}`), "token @@ kedaluwarsa", jwt(`{"alg":"RS256","typ":"JWT"}`),
				"Bearer @@", jwt(`{"alg":"ES256"}`), "jwt=@@&a=1", jwt(`{"alg":"none"}`), `"@@"`, jwt(`{"alg":"HS512"}`),
				"(@@)", jwt(`{"alg":"PS256"}`), "cookie: s=@@;", jwt(`{"alg":"EdDSA"}`), "lihat @@.", jwt(`{"alg":"HS384"}`),
				"\n@@\n", jwt(`{"typ":"JWT","alg":"HS256"}`), "id:@@", jwt(`{"alg":"RS512","kid":"a"}`),
			),
			none: []string{
				jwt(`{"typ":"JWT"}`), jwt(`bukan json`), "eyJhbGci", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0",
				"a.b.c", "versi 1.2.3", "www.contoh.co.id", "x" + jwt(`{"alg":"HS256"}`), "eyJ.eyJ.sig", "base64 eyJhIjoxfQ==",
			},
		},
		"DB_CONNECTION": {
			found: found(
				"@@", "postgres://weir:s3cret@db:5432/weir", "DATABASE_URL=@@", "postgresql://u:p4ss@localhost/x?sslmode=disable",
				"pakai @@.", "mysql://root:toor@10.0.0.1:3306/app", "@@", "mongodb+srv://admin:pw@cluster0.example.net/db",
				"REDIS=@@", "redis://:sandi@redis:6379/0", "(@@)", "amqp://guest:guest@mq:5672/", "@@", "smtp://a%40b.co:pw@mail:587",
				"proxy @@ aktif", "http://user:pass@proxy.local:8080", `"url":"@@"`, "jdbc:postgresql://u:p@h/d"[5:], "@@", "ftp://a:b%21@files.local",
			),
			none: []string{
				"postgres://db:5432/weir", "postgres://weir@db/weir", "https://contoh.id/a:b@c", "mysql://localhost",
				"redis://redis:6379", "email a:b@contoh.com", "http://[::1]:8080/x", "jam 10:30@kantor",
				"postgres://weir:${DB_PASSWORD}@db/weir", "://u:p@h",
			},
		},
		"HEALTH_TERMS": {
			found: found(
				"pasien @@ tipe 2", "diabetes", "riwayat: @@", "Hipertensi", "dia punya @@", "kencing manis",
				"@@ stadium 3", "Kanker Payudara", "has @@ since 2019", "high blood pressure", "hasil tes @@ positif", "HIV",
				"terkena @@ minggu lalu", "demam berdarah", "with @@ today", "Crohn's disease", "@@ kambuh", "asmanya",
				"tested for @@", "COVID-19", "sedang @@ 3 bulan", "hamil", "gangguan: @@.", "gangguan  kecemasan",
			),
			none: []string{
				"saya mau beli obat", "komputer kena virus", "I feel cold", "tagihan bulan ini", "kankerous",
				"diabetesx", "tekanan. Darah", "gagal, ginjal", "keystroke logger", "the Great Depression", "ayanda datang",
			},
		},
	}
}

func TestHealthLists(t *testing.T) {
	for name, list := range map[string]string{"en": packs.HealthTermsEN, "id": packs.HealthTermsID} {
		d := newDictionary(list)
		if len(d.terms) < 150 || !strings.Contains(list, "# Source:") {
			t.Errorf("%s: %d terms", name, len(d.terms))
		}
		// Every listed term is found in running text.
		for term := range d.terms {
			if got := d.find("x " + term + " y"); len(got) != 1 {
				t.Errorf("%s: %q found %d times", name, term, len(got))
			}
		}
	}
}

func TestDictionaryLongestTerm(t *testing.T) {
	text := "Kanker payudara-nya, lalu diabetes"
	spans, err := Dictionaries()[0].Detect(context.Background(), text)
	if err != nil || len(spans) != 2 || text[spans[0].Start:spans[0].End] != "Kanker payudara" {
		t.Errorf("%+v %v", spans, err)
	}
}

// A part of real AWS key ids holds no digit. The values are built here.
func TestAWSKeyWithoutDigits(t *testing.T) {
	for text, want := range map[string]int{
		"key " + "AKIA" + "ABCDEFGHIJKLMNOP ditolak": 1,
		"region ASIAPACIFICDIVISIONS":                0,
	} {
		spans, err := detector{"SECRET_API_KEY", PackSecrets, findAPIKeys}.Detect(context.Background(), text)
		if err != nil || len(spans) != want {
			t.Errorf("%q: %v, %v", text, spans, err)
		}
	}
}
