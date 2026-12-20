package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode"
)

const (
	maxReleaseMetadataBytes = int64(1 << 20)
	maxSHA256SUMSBytes      = int64(1 << 20)
	maxTrustRootBytes       = int64(1 << 20)
	maxSigningKeyBytes      = int64(4 << 10)
)

var errSymlinkComponent = errors.New("path contains a symlink component")

// decodeStrictJSON rejects case-insensitive duplicate object keys, case-alias
// or unknown fields and trailing data before decoding into target.
func decodeStrictJSON(data []byte, target any, what string) error {
	if err := checkStrictJSONKeys(data, target); err != nil {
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

func checkDuplicateJSONKeys(data []byte) error {
	return checkStrictJSONKeys(data, nil)
}

func checkStrictJSONKeys(data []byte, target any) error {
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

func validateReleaseNameRune(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
		r == '.' || r == '_' || r == '-' || r == '+'
}

func validateReleaseVersion(version string) error {
	if version == "" || version == "." || version == ".." || strings.HasPrefix(version, ".") {
		return fmt.Errorf("invalid release version %q", version)
	}
	for _, r := range version {
		if !validateReleaseNameRune(r) {
			return fmt.Errorf("invalid release version %q", version)
		}
	}
	return nil
}

func validateReleaseTag(tag, version string) error {
	if tag == "" || tag == "." || tag == ".." || strings.HasPrefix(tag, ".") {
		return fmt.Errorf("invalid release tag %q", tag)
	}
	for _, r := range tag {
		if !validateReleaseNameRune(r) {
			return fmt.Errorf("invalid release tag %q", tag)
		}
	}
	if want := "v" + version; tag != want {
		return fmt.Errorf("release tag %q does not match version %q", tag, version)
	}
	return nil
}

func validateReleaseFileName(name string) error {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, '\x00') ||
		filepath.Base(name) != name {
		return fmt.Errorf("invalid release file name %q", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid release file name %q", name)
		}
	}
	return nil
}

func rejectSymlinkComponents(path, label string) error {
	if path == "" {
		return fmt.Errorf("%s path is empty", label)
	}
	if strings.ContainsRune(path, '\x00') {
		return fmt.Errorf("%s path contains NUL", label)
	}
	cleaned := filepath.Clean(path)
	absolute := cleaned
	if !filepath.IsAbs(absolute) {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve %s path: %w", label, err)
		}
		absolute = filepath.Join(cwd, cleaned)
	}
	volume := filepath.VolumeName(absolute)
	remainder := strings.TrimPrefix(absolute, volume)
	current := volume
	if current == "" && strings.HasPrefix(remainder, string(filepath.Separator)) {
		current = string(filepath.Separator)
		remainder = strings.TrimPrefix(remainder, string(filepath.Separator))
	} else if current != "" && strings.HasPrefix(remainder, string(filepath.Separator)) {
		current += string(filepath.Separator)
		remainder = strings.TrimPrefix(remainder, string(filepath.Separator))
	}
	for _, segment := range strings.Split(remainder, string(filepath.Separator)) {
		if segment == "" || segment == "." {
			continue
		}
		if current == "" || strings.HasSuffix(current, string(filepath.Separator)) {
			current += segment
		} else {
			current += string(filepath.Separator) + segment
		}
		info, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("%s path: %w", label, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s %w", label, errSymlinkComponent)
		}
	}
	return nil
}

func cleanReleaseDirectoryPath(dir, label string) (string, error) {
	if err := rejectSymlinkComponents(dir, label); err != nil {
		return "", err
	}
	cleaned := filepath.Clean(dir)
	info, err := os.Lstat(cleaned)
	if err != nil {
		return "", fmt.Errorf("stat release directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s %w", label, errSymlinkComponent)
	}
	if !info.IsDir() {
		return "", errors.New("release path must be a plain directory")
	}
	return cleaned, nil
}

func listSafeReleaseEntries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read release directory: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("stat release entry %s: %w", name, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("release path contains a symlink entry %s", name)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("release entry %s is not a regular file", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func auditReleaseFileSet(actual, expected []string) error {
	actual = append([]string(nil), actual...)
	expected = append([]string(nil), expected...)
	sort.Strings(actual)
	sort.Strings(expected)
	actualSet := make(map[string]bool, len(actual))
	for _, name := range actual {
		actualSet[name] = true
	}
	expectedSet := make(map[string]bool, len(expected))
	for _, name := range expected {
		expectedSet[name] = true
	}
	for _, name := range expected {
		if !actualSet[name] {
			return fmt.Errorf("missing asset: %s", name)
		}
	}
	for _, name := range actual {
		if !expectedSet[name] {
			return fmt.Errorf("extra asset: %s", name)
		}
	}
	return nil
}

func readBoundedRegularFile(path, label string, maxBytes int64) ([]byte, error) {
	if err := rejectSymlinkComponents(path, label); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", label, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s must be a regular non-symlink file", label)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("%s exceeds maximum size %d bytes", label, maxBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", label, err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", label, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds maximum size %d bytes", label, maxBytes)
	}
	return data, nil
}

func readReleaseFile(dir, name string) ([]byte, error) {
	if err := validateReleaseFileName(name); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, name)
	return readBoundedRegularFile(path, name, maxReleaseMetadataBytes)
}

func hashReleaseFile(dir, name string) (string, error) {
	if err := validateReleaseFileName(name); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := rejectSymlinkComponents(path, name); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular non-symlink file", name)
	}
	return hashFile(path)
}

func writeReleaseFile(dir, name string, data []byte) error {
	if err := validateReleaseFileName(name); err != nil {
		return err
	}
	if err := rejectSymlinkComponents(dir, "release directory"); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	if err := rejectSymlinkComponents(path, name); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("release output %s must be a regular non-symlink file", name)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat release output %s: %w", name, err)
	}
	if err := os.WriteFile(path, data, archiveMode); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}
