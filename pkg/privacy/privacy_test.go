package privacy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/egiwibowo13/weir/pkg/privacy"
)

func TestOptions(t *testing.T) {
	if _, err := privacy.NewEngine(privacy.Options{Packs: []string{"ghost"}}); !errors.Is(err, privacy.ErrUnknownPack) {
		t.Fatalf("err = %v", err)
	}
	only, err := privacy.NewEngine(privacy.Options{Packs: []string{privacy.PackIndonesia}})
	if err != nil {
		t.Fatal(err)
	}
	text := "rina@contoh.co.id NIK 3171014101900001"
	found, err := only.Scan(context.Background(), []string{text})
	if err != nil || len(found.Texts[0]) != 1 || found.Texts[0][0].Type != "ID_NIK" {
		t.Errorf("%v, %v", found.Texts, err)
	}
	other, err := privacy.NewEngine(privacy.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Without a secret every engine makes its own tokens.
	if only.Tokenize(text, found.Texts[0], privacy.Mapping{}) == other.Tokenize(text, found.Texts[0], privacy.Mapping{}) {
		t.Error("two engines share tokens")
	}
}
