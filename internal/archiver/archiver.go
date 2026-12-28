/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package archiver provides a ports.Archiver implementation that creates ZIP
// archives.
package archiver

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ZipArchiver creates ZIP archives in pathToFolder using a pool of workers.
type ZipArchiver struct {
	pathToFolder string
	basePath     string
	nameZip      string
	maxWorkers   int
}

// NewZipArchiver creates a ZipArchiver that stores the archive in pathToFolder,
// calculates entry names relative to basePath, and uses up to maxWorkers
// goroutines. Values less than 1 for maxWorkers default to 1.
func NewZipArchiver(pathToFolder, basePath, nameZip string, maxWorkers int) *ZipArchiver {
	if maxWorkers < 1 {
		maxWorkers = 1
	}

	return &ZipArchiver{
		pathToFolder: pathToFolder,
		basePath:     basePath,
		nameZip:      nameZip,
		maxWorkers:   maxWorkers,
	}
}

// Start creates a ZIP archive from paths and returns its full path.
func (a *ZipArchiver) Start(paths ...string) (string, error) {
	if err := a.isFolder(); err != nil {
		return "", fmt.Errorf("archiver: failed to start: %w", err)
	}

	if len(paths) == 0 {
		return "", errors.New("archiver: no files to archive")
	}

	archivePath := filepath.Join(a.pathToFolder, a.nameZip)

	zipFile, err := os.OpenFile(archivePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", fmt.Errorf("archiver: failed to open archive file: %w", err)
	}

	zipWriter := zip.NewWriter(zipFile)
	writeErr := a.writeFiles(zipWriter, paths)
	zipErr := zipWriter.Close()
	fileErr := zipFile.Close()

	if writeErr != nil {
		_ = os.Remove(archivePath)
		return "", writeErr
	}
	if zipErr != nil {
		_ = os.Remove(archivePath)
		return "", fmt.Errorf("archiver: failed to close zip writer: %w", zipErr)
	}
	if fileErr != nil {
		_ = os.Remove(archivePath)
		return "", fmt.Errorf("archiver: failed to close archive file: %w", fileErr)
	}

	return archivePath, nil
}

func (a *ZipArchiver) writeFiles(zipWriter *zip.Writer, paths []string) error {
	workerCount := a.maxWorkers
	if workerCount > len(paths) {
		workerCount = len(paths)
	}

	jobs := make(chan string, len(paths))
	errs := make(chan error, len(paths))

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for filePath := range jobs {
				if err := addFileToZip(zipWriter, filePath, a.basePath, &mu); err != nil {
					errs <- fmt.Errorf("archiver: add %s: %w", filePath, err)
				}
			}
		}()
	}

	for _, filePath := range paths {
		jobs <- filePath
	}
	close(jobs)
	wg.Wait()
	close(errs)

	var allErrors []error
	for err := range errs {
		allErrors = append(allErrors, err)
	}

	if len(allErrors) > 0 {
		return errors.Join(allErrors...)
	}
	return nil
}

// addFileToZip adds a single file to the ZIP archive. zip.Writer is not safe
// for concurrent use, so writing the header and data is protected by mu.
func addFileToZip(zipWriter *zip.Writer, filename, basePath string, mu *sync.Mutex) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to get file info for %s: %w", filename, err)
	}

	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return fmt.Errorf("failed to create file header: %w", err)
	}

	relativePath, err := filepath.Rel(basePath, filename)
	if err != nil {
		return fmt.Errorf("failed to calculate relative path for %s: %w", filename, err)
	}

	header.Name = filepath.ToSlash(relativePath)
	header.Method = zip.Deflate

	mu.Lock()
	defer mu.Unlock()

	writer, err := zipWriter.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("failed to create zip header for %s: %w", filename, err)
	}

	if _, err := io.Copy(writer, file); err != nil {
		return fmt.Errorf("failed to add file %s to archive: %w", filename, err)
	}

	return nil
}

func (a *ZipArchiver) isFolder() error {
	info, err := os.Stat(a.pathToFolder)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("folder %s does not exist: %w", a.pathToFolder, err)
		}
		return fmt.Errorf("failed to get folder info for %s: %w", a.pathToFolder, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", a.pathToFolder)
	}

	return nil
}

// IsZip reports whether path has a .zip extension.
func IsZip(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".zip")
}
