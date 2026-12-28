/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package walker provides a filesystem walker that skips files with excluded
// extensions.
package walker

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cyril-zenuk/go-fox/internal/extension"
)

// Walker walks a folder and filters files using the extensions stored in
// pathToExtension.
type Walker struct {
	pathToFolder    string
	pathToExtension string
}

// New creates a Walker for the given folder and extension config file.
func New(path string, pathToExtension string) Walker {
	return Walker{pathToFolder: path, pathToExtension: pathToExtension}
}

// Walk recursively walks the folder and returns paths of files whose
// extensions are not present in the extension config file.
func (w *Walker) Walk() ([]string, error) {
	info, err := os.Stat(w.pathToFolder)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("Walk: folder %s does not exist: %w", w.pathToFolder, err)
		}
		return nil, fmt.Errorf("Walk: failed to get file info: %w", err)
	}

	if !info.IsDir() {
		return nil, fmt.Errorf("Walk: %s is not a folder", w.pathToFolder)
	}

	excluded, err := extension.GetExtension(w.pathToExtension)
	if err != nil {
		return nil, err
	}

	paths := make([]string, 0, 100)

	//TODO rewrite walk to walkdir
	err = filepath.Walk(w.pathToFolder, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		if extension.IsExcluded(info.Name(), excluded) {
			return nil
		}

		paths = append(paths, path)
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("Walk: %w", err)
	}

	return paths, nil
}
