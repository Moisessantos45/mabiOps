package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type JSONStringArray []string
type Uint64Array []uint64

func (a JSONStringArray) Value() (driver.Value, error) {
	return json.Marshal(a)
}

func (a *Uint64Array) Scan(value any) error {
	if value == nil {
		*a = Uint64Array{}
		return nil
	}

	str, ok := value.(string)
	if !ok {
		return fmt.Errorf("Uint64Array.Scan: expected string, got %T", value)
	}

	// Quitar llaves: "{1,2,3}" → "1,2,3"
	str = strings.TrimPrefix(str, "{")
	str = strings.TrimSuffix(str, "}")

	if str == "" {
		*a = Uint64Array{}
		return nil
	}

	parts := strings.Split(str, ",")
	result := make(Uint64Array, 0, len(parts))

	for _, p := range parts {
		p = strings.TrimSpace(p)
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return fmt.Errorf("Uint64Array.Scan: failed to parse %q: %w", p, err)
		}
		result = append(result, n)
	}

	*a = result
	return nil
}

func (a *JSONStringArray) Scan(value any) error {
	if value == nil {
		*a = JSONStringArray{}
		return nil
	}

	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}

	return json.Unmarshal(b, a)
}

func (a Uint64Array) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	parts := make([]string, len(a))
	for i, v := range a {
		parts[i] = strconv.FormatUint(v, 10)
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}
