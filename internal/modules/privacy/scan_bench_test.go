package privacy

import (
	"context"
	"strings"
	"testing"
)

// repeatTo builds a text of about size bytes from the given unit.
func repeatTo(unit string, size int) string {
	return strings.Repeat(unit, size/len(unit)+1)[:size]
}

// BenchmarkScan32KB measures a full scan with every built in detector (NER off) on a 32 KB
// text. "prose" has few findings; "dense" is packed with identity numbers, emails, phones,
// cards and secrets, the worst case noted in plan section 9 (T23b).
func BenchmarkScan32KB(b *testing.B) {
	const size = 32 * 1024
	texts := map[string]string{
		"prose": repeatTo("Tim keuangan menyiapkan laporan kuartal ketiga dan membahas anggaran proyek bersama vendor. ", size),
		"dense": repeatTo("NIK 3171012501900001 telp 081234567890 email budi.santoso@contoh.co.id kartu 4111 1111 1111 1111 "+
			"NPWP 09.254.294.3-407.000 token ghp_a1B2c3D4e5F6g7H8i9J0k1L2m3N4o5P6q7R8 ", size),
	}
	svc := New(Deps{}).Service()
	for name, text := range texts {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			for b.Loop() {
				if _, err := svc.Scan(context.Background(), []string{text}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
