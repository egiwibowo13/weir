//go:build ner

package privacy

import (
	"context"
	"os"
	"testing"

	"github.com/egiwibowo13/weir/internal/platform/config"
)

// Needs a running NER service: go test -tags ner ./internal/modules/privacy
func TestNERService(t *testing.T) {
	url := os.Getenv("WEIR_NER_URL")
	if url == "" {
		url = "http://127.0.0.1:8000"
	}
	svc := New(Deps{NER: config.NER{Enabled: true, URL: url, TimeoutMS: 2000}}).Service()
	text := "🙂 My name is John Smith, phone 081234567890."
	got, err := svc.Scan(context.Background(), []string{text})
	if err != nil || len(got.Failed) != 0 {
		t.Fatalf("%v %v", got.Failed, err)
	}
	found := map[string]string{}
	for _, s := range got.Texts[0] {
		found[s.Type] = text[s.Start:s.End]
	}
	if found["PERSON"] != "John Smith" || found["PHONE"] != "081234567890" {
		t.Errorf("types %d, %+v", len(found), got.Texts[0])
	}
}
