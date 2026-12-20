// Package strictjson provides strict JSON key validation and decoding shared by
// corpus and release decoders.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode"
)

// Decode rejects case-insensitive duplicate object keys, case-alias or unknown
// fields and trailing data before decoding into target.
func Decode(data []byte, target any, what string) error {
	if err := CheckKeys(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", what, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", what, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: trailing data", what)
	}
	return nil
}

// CheckDuplicateKeys rejects exact or case-insensitive duplicate object keys.
func CheckDuplicateKeys(data []byte) error {
	return CheckKeys(data, nil)
}

// CheckKeys rejects duplicate object keys and enforces exact declared field
// names and unknown-field rejection for struct targets in target.
func CheckKeys(data []byte, target any) error {
	var targetType reflect.Type
	if target != nil {
		targetType = reflect.TypeOf(target)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := scanJSONValue(decoder, targetType); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

func scanJSONValue(decoder *json.Decoder, targetType reflect.Type) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		return scanJSONObject(decoder, derefJSONType(targetType))
	case '[':
		return scanJSONArray(decoder, derefJSONType(targetType))
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
}

func scanJSONObject(decoder *json.Decoder, targetType reflect.Type) error {
	var fields map[string]reflect.Type
	var foldedFields map[string]string
	var mapElem reflect.Type
	if targetType != nil {
		switch targetType.Kind() {
		case reflect.Struct:
			fields, foldedFields = jsonStructFields(targetType)
		case reflect.Map:
			mapElem = derefJSONType(targetType.Elem())
		}
	}
	seen := map[string]string{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return errors.New("object key is not a string")
		}
		folded := foldJSONKey(key)
		if previous, exists := seen[folded]; exists {
			return fmt.Errorf("duplicate JSON key %q (conflicts with %q)", key, previous)
		}
		seen[folded] = key
		var fieldType reflect.Type
		if fields != nil {
			exactType, exact := fields[key]
			if !exact {
				if declared, alias := foldedFields[folded]; alias {
					return fmt.Errorf("unknown field %q (field names are exact; declared field is %q)", key, declared)
				}
				return fmt.Errorf("unknown field %q", key)
			}
			fieldType = derefJSONType(exactType)
		} else if mapElem != nil {
			fieldType = mapElem
		}
		if err := scanJSONValue(decoder, fieldType); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	return err
}

func scanJSONArray(decoder *json.Decoder, targetType reflect.Type) error {
	var elemType reflect.Type
	if targetType != nil {
		switch targetType.Kind() {
		case reflect.Slice, reflect.Array:
			elemType = derefJSONType(targetType.Elem())
		}
	}
	for decoder.More() {
		if err := scanJSONValue(decoder, elemType); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	return err
}

func derefJSONType(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func jsonStructFields(t reflect.Type) (map[string]reflect.Type, map[string]string) {
	fields := map[string]reflect.Type{}
	folded := map[string]string{}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		tag := field.Tag.Get("json")
		name := field.Name
		if tag != "" {
			if tag == "-" {
				continue
			}
			if tagged, _, _ := strings.Cut(tag, ","); tagged != "" {
				name = tagged
			}
		}
		fields[name] = field.Type
		foldedName := foldJSONKey(name)
		if existing, ok := folded[foldedName]; !ok || name < existing {
			folded[foldedName] = name
		}
	}
	return fields, folded
}

func foldJSONKey(key string) string {
	var builder strings.Builder
	builder.Grow(len(key))
	for _, r := range key {
		min := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < min {
				min = next
			}
		}
		builder.WriteRune(min)
	}
	return builder.String()
}
