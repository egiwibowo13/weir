package httpx

import (
	"encoding/json"
	"fmt"
)

// Optional tells an absent JSON field from an explicit null, for PATCH bodies.
type Optional[T any] struct {
	Set   bool
	Value *T // nil when the field was null
}

// UnmarshalJSON implements json.Unmarshaler.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if err := json.Unmarshal(data, &o.Value); err != nil {
		return fmt.Errorf("httpx: decode field: %w", err)
	}
	return nil
}
