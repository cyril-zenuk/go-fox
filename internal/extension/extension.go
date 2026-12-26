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

// cutExtension parses a space-separated list of file extensions in input and
// returns them as a set. It returns an error if the input is empty, contains
// commas, or has an item that is not an extension.
func cutExtension(input string) (map[string]bool, error) {
	items := strings.Fields(input)
	if len(items) == 0 {
		return nil, errors.New("cutExtension error: the user input is empty")
	}

	if strings.Contains(input, ",") {
		return nil, errors.New("cutExtension error: invalid format, use spaces instead of commas, e.g. .json .exe .txt")
	}

	extensions := make(map[string]bool, 50)

	for _, v := range items {
		n := strings.Index(v, ".")

		if n == -1 {
			return nil, fmt.Errorf("cutExtension error: %s is not an extension", v)
		}

		exten := v[n:]

		if len(exten) == 1 {
			return nil, fmt.Errorf("cutExtension error: %s is not an extension", exten)
		}

		extensions[exten] = true
	}

	return extensions, nil
}

// CreateExtension creates or truncates the file at path and writes the
// validated set of file extensions from input to it as JSON.
func CreateExtension(path string, input string) error {

	input = strings.TrimSpace(input)

	extension, err := cutExtension(input)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("CreateExtension: failed to open or create file: %w", err)
	}

	defer file.Close()

	encoder := json.NewEncoder(file)

	err = encoder.Encode(extension)
	if err != nil {
		return fmt.Errorf("CreateExtension: failed to encode extensions: %w", err)
	}

	return nil

}
