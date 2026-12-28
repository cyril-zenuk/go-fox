/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package extension provides helpers for parsing, validating, and storing
// file extension restrictions supplied by the user.
package extension

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// isValidExtension reports whether ext is a valid dotted file extension such
// as ".json" or ".tar.gz".
func isValidExtension(ext string) bool {
	return len(ext) > 1 &&
		strings.HasPrefix(ext, ".") &&
		!strings.HasSuffix(ext, ".") &&
		!strings.Contains(ext, "..")
}

// CutExtension parses a space-separated list of file extensions in input and
// returns them as a set. It returns an error if the input is empty, contains
// commas, or has an item that is not a valid extension.
func CutExtension(input string) (map[string]bool, error) {
	items := strings.Fields(input)
	if len(items) == 0 {
		return nil, errors.New("CutExtension error: the user input is empty")
	}

	if strings.Contains(input, ",") {
		return nil, errors.New("CutExtension error: invalid format, use spaces instead of commas, e.g. .json .exe .txt")
	}

	extensions := make(map[string]bool, len(items))

	for _, v := range items {
		if !isValidExtension(v) {
			return nil, fmt.Errorf("CutExtension error: %q is not a valid extension", v)
		}

		extensions[v] = true
	}

	return extensions, nil
}

// CreateExtension creates or truncates the file at path and writes the
// validated set of file extensions from input to it as JSON.
func CreateExtension(path, input string) error {
	extensions, err := CutExtension(strings.TrimSpace(input))
	if err != nil {
		return err
	}

	if err := writeExtension(path, extensions); err != nil {
		return fmt.Errorf("CreateExtension error -> %w", err)
	}

	return nil
}

// writeExtension writes the given extensions to path as JSON, creating or
// truncating the file.
func writeExtension(path string, ext map[string]bool) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("writeExtension: failed to open or create file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	if err := encoder.Encode(ext); err != nil {
		return fmt.Errorf("writeExtension: failed to encode extensions: %w", err)
	}
	return nil
}

// GetExtension reads the file at path and decodes the stored set of file
// extensions from JSON.
func GetExtension(path string) (map[string]bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("GetExtension error: %w", err)
	}
	defer file.Close()

	extensions := make(map[string]bool)
	decoder := json.NewDecoder(file)

	if err := decoder.Decode(&extensions); err != nil {
		return nil, fmt.Errorf("GetExtension error: %w", err)
	}

	for ext := range extensions {
		if !isValidExtension(ext) {
			return nil, fmt.Errorf("GetExtension error: %q is not a valid extension", ext)
		}
	}

	return extensions, nil
}

// RemoveByKey removes the given extension from the JSON file at path.
func RemoveByKey(path string, nameExtension string) error {
	extension, err := GetExtension(path)
	if err != nil {
		return err
	}

	delete(extension, nameExtension)
	if err := writeExtension(path, extension); err != nil {
		return fmt.Errorf("RemoveByKey error -> %w", err)
	}
	return nil
}

// IsExcluded reports whether name has any extension present in extensions.
// It checks every suffix starting at a dot, so compound extensions like
// ".tar.gz" are matched as well as simple ones like ".gz".
func IsExcluded(name string, extensions map[string]bool) bool {
	for i := 0; i < len(name); i++ {
		if name[i] == '.' && extensions[name[i:]] {
			return true
		}
	}
	return false
}
