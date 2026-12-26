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

// cutExtension parses a space-separated list of file extensions in input and
// returns them as a set. It returns an error if the input is empty, contains
// commas, or has an item that is not a valid extension.
func cutExtension(input string) (map[string]bool, error) {
	items := strings.Fields(input)
	if len(items) == 0 {
		return nil, errors.New("cutExtension error: the user input is empty")
	}

	if strings.Contains(input, ",") {
		return nil, errors.New("cutExtension error: invalid format, use spaces instead of commas, e.g. .json .exe .txt")
	}

	extensions := make(map[string]bool, len(items))

	for _, v := range items {
		if !isValidExtension(v) {
			return nil, fmt.Errorf("cutExtension error: %q is not a valid extension", v)
		}

		extensions[v] = true
	}

	return extensions, nil
}

// CreateExtension creates or truncates the file at path and writes the
// validated set of file extensions from input to it as JSON.
func CreateExtension(path, input string) error {
	extensions, err := cutExtension(strings.TrimSpace(input))
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("CreateExtension: failed to open or create file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	if err := encoder.Encode(extensions); err != nil {

		return fmt.Errorf("CreateExtension: failed to encode extensions: %w", err)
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

	if extensions == nil {
		return nil, errors.New("GetExtension error: extension data is null")
	}

	for ext := range extensions {
		if !isValidExtension(ext) {
			return nil, fmt.Errorf("GetExtension error: %q is not a valid extension", ext)
		}
	}

	return extensions, nil
}
