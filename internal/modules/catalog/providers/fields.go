package providers

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// Extra holds JSON fields this package does not know. They are passed through
// unchanged (plan section 9), so they are NOT covered by anything that only
// reads the typed fields.
type Extra map[string]json.RawMessage

// decodeFields fills the struct behind target from exact key matches and
// returns the other keys. encoding/json alone also matches keys that differ in
// case, which would let "Messages" stand in for "messages"; such keys are
// dropped.
func decodeFields(data []byte, target any) (Extra, error) {
	var raw Extra
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("providers: decode object: %w", err)
	}
	value := reflect.ValueOf(target).Elem()
	var names []string
	for i := range value.NumField() {
		name, _, _ := strings.Cut(value.Type().Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		names = append(names, name)
		if field, ok := raw[name]; ok {
			if err := json.Unmarshal(field, value.Field(i).Addr().Interface()); err != nil {
				return nil, fmt.Errorf("providers: field %s: %w", name, err)
			}
			delete(raw, name)
		}
	}
	for key := range raw {
		for _, name := range names {
			if strings.EqualFold(key, name) {
				delete(raw, key)
			}
		}
	}
	if len(raw) == 0 {
		return nil, nil
	}
	return raw, nil
}

// encodeFields writes the known struct plus the extra keys. Known keys win.
func encodeFields(known any, extra Extra) ([]byte, error) {
	encoded, err := json.Marshal(known)
	if err != nil || len(extra) == 0 {
		return encoded, err
	}
	var merged Extra
	if err := json.Unmarshal(encoded, &merged); err != nil {
		return nil, fmt.Errorf("providers: merge fields: %w", err)
	}
	for key, value := range extra {
		if _, ok := merged[key]; !ok {
			merged[key] = value
		}
	}
	return json.Marshal(merged)
}
