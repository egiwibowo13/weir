package privacy_test

import (
	"context"
	"fmt"

	"github.com/egiwibowo13/weir/pkg/privacy"
)

func Example() {
	engine, err := privacy.NewEngine(privacy.Options{Secret: []byte("keep this secret")})
	if err != nil {
		panic(err)
	}
	text := "Email me at rina@contoh.co.id"
	found, err := engine.Scan(context.Background(), []string{text})
	if err != nil || len(found.Failed) > 0 {
		panic("the text was not fully checked")
	}

	mapping := privacy.Mapping{}
	safe := engine.Tokenize(text, found.Texts[0], mapping)
	fmt.Println(found.Texts[0][0].Type, len(mapping), safe != text)

	// safe goes to the model. Its answer is restored with the same mapping.
	answer, unresolved := engine.Restore("Sure. "+safe, mapping)
	fmt.Println(answer, len(unresolved))
	// Output:
	// EMAIL 1 true
	// Sure. Email me at rina@contoh.co.id 0
}
