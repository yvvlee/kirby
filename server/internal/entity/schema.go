package entity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yvvlee/kirby/server/internal/util/set"
	"github.com/yvvlee/kirby/server/proto/common"
)

type Schema struct {
	structures map[string]*common.Structure
	enums      map[string]*common.ConfigEnum
}

var (
	schemaKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	enumValuePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// NewSchema resolves references and rejects cycles before values are processed.
//
// Parameters: structures and enums are the complete configuration definitions.
// Returns: a schema with unique validated definitions.
// Throws: an invalid-definition, duplicate-key, missing-reference, or cycle error.
func NewSchema(structures []*common.Structure, enums []*common.ConfigEnum) (*Schema, error) {
	result := &Schema{
		structures: make(map[string]*common.Structure, len(structures)),
		enums:      make(map[string]*common.ConfigEnum, len(enums)),
	}
	for _, item := range structures {
		if item == nil || !validKey(item.Key) {
			return nil, Invalid("structure key is required")
		}
		if !validName(item.Name) {
			return nil, Invalid("structure name is required")
		}
		if utf8.RuneCountInString(item.Description) > 255 {
			return nil, Invalid("structure description exceeds 255 characters")
		}
		if _, exists := result.structures[item.Key]; exists {
			return nil, Conflict("duplicate structure key %s", item.Key)
		}
		result.structures[item.Key] = item
	}
	for _, item := range enums {
		if item == nil || !validKey(item.Key) || !validName(item.Name) || utf8.RuneCountInString(item.Description) > 255 || len(item.Values) == 0 {
			return nil, Invalid("enum key and values are required")
		}
		if _, exists := result.enums[item.Key]; exists {
			return nil, Conflict("duplicate enum key %s", item.Key)
		}
		if err := validateEnumValues(item); err != nil {
			return nil, err
		}
		result.enums[item.Key] = item
	}
	for _, item := range structures {
		if err := result.validateStructureFields(item); err != nil {
			return nil, err
		}
	}
	if err := result.validateCycles(); err != nil {
		return nil, err
	}
	return result, nil
}

func validateEnumValues(item *common.ConfigEnum) error {
	seen := set.New[string]()
	for _, option := range item.Values {
		if option == nil || !enumValuePattern.MatchString(option.Value) || !validName(option.Label) || utf8.RuneCountInString(option.Description) > 255 || seen.Contains(option.Value) {
			return Invalid("enum %s contains an invalid or duplicate value", item.Key)
		}
		seen.Add(option.Value)
	}
	return nil
}

func (s *Schema) validateStructureFields(item *common.Structure) error {
	seen := set.New[string]()
	for _, field := range item.Fields {
		if field == nil || !validKey(field.Key) || !validName(field.Name) || utf8.RuneCountInString(field.Description) > 255 || seen.Contains(field.Key) {
			return Invalid("structure %s contains an invalid or duplicate field", item.Key)
		}
		seen.Add(field.Key)
		if err := s.validateType(field.Type); err != nil {
			return err
		}
	}
	return nil
}

// ValidateConfig checks JSON values against the resolved definition graph.
//
// Parameters: config contains the declared type and encoded value.
// Returns: nil when the value satisfies the schema.
// Throws: an error describing malformed JSON, mismatched values, or invalid references.
func (s *Schema) ValidateConfig(config *common.Config) error {
	if config == nil || config.Type == nil || !validKey(config.Key) {
		return Invalid("config and type are required")
	}
	if err := s.validateType(config.Type); err != nil {
		return err
	}
	value, err := decodeJSON(config.Value)
	if err != nil {
		return Invalid("config value is not valid JSON: %v", err)
	}
	root := &common.Field{
		Key:     config.Key,
		Name:    config.Key,
		IsArray: config.IsArray,
		Type:    config.Type,
	}
	return s.validateValue(root, value, "$", set.New[string]())
}

func validKey(value string) bool {
	return len(value) <= 64 && schemaKeyPattern.MatchString(value)
}

func validName(value string) bool {
	length := utf8.RuneCountInString(value)
	return strings.TrimSpace(value) != "" && length <= 64
}

// DefaultValue constructs an editable JSON value for a declared type.
//
// Parameters: configType selects the field type; isArray selects collection semantics.
// Returns: the encoded default value.
// Throws: an error for an invalid type, cycle, or JSON-encoding failure.
func (s *Schema) DefaultValue(configType *common.Field_Type, isArray bool) (string, error) {
	if err := s.validateType(configType); err != nil {
		return "", err
	}
	field := &common.Field{
		Key:     "value",
		Name:    "value",
		Type:    configType,
		IsArray: isArray,
	}
	value, err := s.defaultValue(field, set.New[string]())
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode default value: %w", err)
	}
	return string(encoded), nil
}

// BuildTree expands structure references for the configuration editor.
//
// Parameters: config supplies the root type and display metadata.
// Returns: the expanded tree.
// Throws: an error for an invalid type or cyclic structure reference.
func (s *Schema) BuildTree(config *common.Config) (*common.TreeNode, error) {
	if config == nil || config.Type == nil {
		return nil, Invalid("config and type are required")
	}
	if err := s.validateType(config.Type); err != nil {
		return nil, err
	}
	root := &common.TreeNode{
		Value: &common.Field{
			Key:         config.Key,
			Name:        "配置值",
			Description: config.Description,
			IsArray:     config.IsArray,
			Type:        config.Type,
		},
	}
	children, err := s.children(config.Type, set.New[string]())
	if err != nil {
		return nil, err
	}
	root.Children = children
	return root, nil
}

// FilterStructureChoices excludes choices that would introduce a reference cycle.
//
// Parameters: items are available structures; ignoreID identifies the structure being edited.
// Returns: the choices that cannot reach the edited structure, and a nil error.
// Throws: none.
func FilterStructureChoices(items []*common.Structure, ignoreID int64) ([]*common.Structure, error) {
	if ignoreID <= 0 {
		return items, nil
	}
	var ignored *common.Structure
	for _, item := range items {
		if item.Id == ignoreID {
			ignored = item
			break
		}
	}
	if ignored == nil {
		return items, nil
	}
	rejected := set.New(ignored.Key)
	for rejectDependentStructures(items, rejected) {
		// Each pass adds dependents until no structure can reach the ignored one.
	}
	result := make([]*common.Structure, 0, len(items))
	for _, item := range items {
		if !rejected.Contains(item.Key) {
			result = append(result, item)
		}
	}
	return result, nil
}

func rejectDependentStructures(items []*common.Structure, rejected *set.Set[string]) bool {
	changed := false
	for _, item := range items {
		if rejected.Contains(item.Key) || !referencesRejectedStructure(item, rejected) {
			continue
		}
		rejected.Add(item.Key)
		changed = true
	}
	return changed
}

func referencesRejectedStructure(item *common.Structure, rejected *set.Set[string]) bool {
	for _, field := range item.Fields {
		if rejected.Contains(field.GetType().GetStructureKey()) {
			return true
		}
	}
	return false
}

func (s *Schema) validateType(fieldType *common.Field_Type) error {
	if fieldType == nil || fieldType.Kind == nil {
		return Invalid("field type is required")
	}
	switch value := fieldType.Kind.(type) {
	case *common.Field_Type_BaseType:
		if value.BaseType < common.Field_STRING || value.BaseType > common.Field_FILE {
			return Invalid("unsupported base type")
		}
	case *common.Field_Type_StructureKey:
		if _, exists := s.structures[value.StructureKey]; !exists {
			return Invalid("referenced structure %s does not exist", value.StructureKey)
		}
	case *common.Field_Type_EnumKey:
		if _, exists := s.enums[value.EnumKey]; !exists {
			return Invalid("referenced enum %s does not exist", value.EnumKey)
		}
	default:
		return Invalid("unsupported field type")
	}
	return nil
}

func (s *Schema) validateCycles() error {
	visiting, visited := set.New[string](), set.New[string]()
	var walk func(string, []string) error
	walk = func(key string, path []string) error {
		if visiting.Contains(key) {
			return Conflict("structure cycle: %s", strings.Join(append(path, key), " -> "))
		}
		if visited.Contains(key) {
			return nil
		}
		visiting.Add(key)
		for _, field := range s.structures[key].Fields {
			dependency := field.GetType().GetStructureKey()
			if dependency == "" {
				continue
			}
			if err := walk(dependency, append(path, key)); err != nil {
				return err
			}
		}
		visiting.Remove(key)
		visited.Add(key)
		return nil
	}
	for key := range s.structures {
		if err := walk(key, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) children(fieldType *common.Field_Type, path *set.Set[string]) ([]*common.TreeNode, error) {
	key := fieldType.GetStructureKey()
	if key == "" {
		return nil, nil
	}
	if path.Contains(key) {
		return nil, Conflict("structure cycle contains %s", key)
	}
	path.Add(key)
	defer path.Remove(key)
	structure := s.structures[key]
	result := make([]*common.TreeNode, 0, len(structure.Fields))
	for _, field := range structure.Fields {
		children, err := s.children(field.Type, path)
		if err != nil {
			return nil, err
		}
		result = append(result, &common.TreeNode{
			Value:    field,
			Children: children,
		})
	}
	return result, nil
}

func (s *Schema) validateValue(field *common.Field, value any, path string, structures *set.Set[string]) error {
	if field.IsArray {
		return s.validateArrayValue(field, value, path, structures)
	}
	switch kind := field.Type.Kind.(type) {
	case *common.Field_Type_BaseType:
		return validateBaseValue(kind.BaseType, value, path)
	case *common.Field_Type_EnumKey:
		return s.validateEnumValue(kind.EnumKey, value, path)
	case *common.Field_Type_StructureKey:
		return s.validateStructureValue(kind.StructureKey, value, path, structures)
	default:
		return Invalid("%s has no field type", path)
	}
}

func (s *Schema) validateArrayValue(field *common.Field, value any, path string, structures *set.Set[string]) error {
	items, ok := value.([]any)
	if !ok {
		return Invalid("%s must be an array", path)
	}
	itemField := &common.Field{
		Key:         field.Key,
		Name:        field.Name,
		Description: field.Description,
		Type:        field.Type,
	}
	for index, item := range items {
		if err := s.validateValue(itemField, item, fmt.Sprintf("%s[%d]", path, index), structures); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) validateEnumValue(key string, value any, path string) error {
	text, ok := value.(string)
	if !ok {
		return Invalid("%s must be an enum string", path)
	}
	for _, option := range s.enums[key].Values {
		if option.Value == text {
			return nil
		}
	}
	return Invalid("%s contains an unknown enum value", path)
}

func (s *Schema) validateStructureValue(key string, value any, path string, structures *set.Set[string]) error {
	object, ok := value.(map[string]any)
	if !ok {
		return Invalid("%s must be an object", path)
	}
	if structures.Contains(key) {
		return Conflict("structure cycle contains %s", key)
	}
	structures.Add(key)
	defer structures.Remove(key)
	definition := s.structures[key]
	if len(object) != len(definition.Fields) {
		return Invalid("%s does not match structure %s", path, key)
	}
	for _, child := range definition.Fields {
		childValue, exists := object[child.Key]
		if !exists {
			return Invalid("%s.%s is required", path, child.Key)
		}
		if err := s.validateValue(child, childValue, path+"."+child.Key, structures); err != nil {
			return err
		}
	}
	return nil
}

func (s *Schema) defaultValue(field *common.Field, structures *set.Set[string]) (any, error) {
	if field.IsArray {
		return []any{}, nil
	}
	switch kind := field.Type.Kind.(type) {
	case *common.Field_Type_BaseType:
		switch kind.BaseType {
		case common.Field_INT, common.Field_DECIMAL:
			return 0, nil
		case common.Field_BOOLEAN:
			return false, nil
		case common.Field_TIME_RANGE, common.Field_DATE_RANGE, common.Field_DATETIME_RANGE:
			return []any{}, nil
		default:
			return "", nil
		}
	case *common.Field_Type_EnumKey:
		return s.enums[kind.EnumKey].Values[0].Value, nil
	case *common.Field_Type_StructureKey:
		return s.defaultStructureValue(kind.StructureKey, structures)
	default:
		return nil, Invalid("field type is required")
	}
}

func (s *Schema) defaultStructureValue(key string, structures *set.Set[string]) (any, error) {
	if structures.Contains(key) {
		return nil, Conflict("structure cycle contains %s", key)
	}
	structures.Add(key)
	defer structures.Remove(key)
	result := make(map[string]any)
	for _, child := range s.structures[key].Fields {
		value, err := s.defaultValue(child, structures)
		if err != nil {
			return nil, err
		}
		result[child.Key] = value
	}
	return result, nil
}

func validateBaseValue(baseType common.Field_BaseType, value any, path string) error {
	valid := false
	switch baseType {
	case common.Field_STRING, common.Field_IMAGE, common.Field_VIDEO, common.Field_FILE:
		_, valid = value.(string)
	case common.Field_INT:
		number, ok := value.(json.Number)
		if ok {
			_, err := strconv.ParseInt(number.String(), 10, 64)
			valid = err == nil
		}
	case common.Field_DECIMAL:
		number, ok := value.(json.Number)
		if ok {
			_, err := strconv.ParseFloat(number.String(), 64)
			valid = err == nil
		}
	case common.Field_BOOLEAN:
		_, valid = value.(bool)
	case common.Field_DATE:
		valid = validTime(value, "2006-01-02")
	case common.Field_TIME:
		valid = validTime(value, "15:04:05")
	case common.Field_DATETIME:
		valid = validTime(value, "2006-01-02 15:04:05")
	case common.Field_DATE_RANGE:
		valid = validRange(value, "2006-01-02")
	case common.Field_TIME_RANGE:
		valid = validRange(value, "15:04:05")
	case common.Field_DATETIME_RANGE:
		valid = validRange(value, "2006-01-02 15:04:05")
	}
	if !valid {
		return Invalid("%s does not match %s", path, baseType.String())
	}
	return nil
}

func validTime(value any, layout string) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	_, err := time.Parse(layout, text)
	return err == nil
}

func validRange(value any, layout string) bool {
	items, ok := value.([]any)
	if !ok || len(items) != 2 {
		return false
	}
	return validTime(items[0], layout) && validTime(items[1], layout)
}

func decodeJSON(value string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.UseNumber()
	var result any
	if err := decoder.Decode(&result); err != nil {
		return nil, err
	}
	if decoder.More() {
		return nil, fmt.Errorf("multiple JSON values")
	}
	if remaining := bytes.TrimSpace([]byte(value)[decoder.InputOffset():]); len(remaining) != 0 {
		return nil, fmt.Errorf("trailing JSON data")
	}
	return result, nil
}
