package conf

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"github.com/go-kratos/kratos/v3/config"
)

// Kratos resolves placeholders as strings. Convert only fields declared as
// numbers or booleans, preserving numeric passwords and leading-zero keys.
func scanConfig(source config.Config, target *Config) error {
	var values map[string]any
	if err := source.Scan(&values); err != nil {
		return err
	}
	if err := convertConfigFields(values, reflect.TypeFor[Config](), ""); err != nil {
		return err
	}
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func convertConfigFields(values map[string]any, schema reflect.Type, prefix string) error {
	for index := range schema.NumField() {
		field := schema.Field(index)
		key := field.Tag.Get("json")
		value, exists := values[key]
		if !exists {
			continue
		}
		converted, err := convertConfigValue(value, field.Type, prefix+key)
		if err != nil {
			return err
		}
		values[key] = converted
	}
	return nil
}

func convertConfigValue(value any, schema reflect.Type, path string) (any, error) {
	if nested, ok := value.(map[string]any); ok && schema.Kind() == reflect.Struct {
		return value, convertConfigFields(nested, schema, path+".")
	}
	text, ok := value.(string)
	if !ok {
		return value, nil
	}
	switch schema.Kind() {
	case reflect.Int:
		number, err := strconv.Atoi(text)
		if err != nil {
			return nil, fmt.Errorf("%s must be an integer", path)
		}
		return number, nil
	case reflect.Bool:
		if text != "true" && text != "false" {
			return nil, fmt.Errorf("%s must be true or false", path)
		}
		return text == "true", nil
	default:
		return value, nil
	}
}
