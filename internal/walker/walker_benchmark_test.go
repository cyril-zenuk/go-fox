/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package walker

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cyril-zenuk/go-fox/internal/extension"
)

func buildBenchmarkTree(b *testing.B, files int, withExclusions bool) (string, string, int) {
	b.Helper()

	root := b.TempDir()
	configPath := filepath.Join(b.TempDir(), "extensions.json")

	if withExclusions {
		if err := extension.CreateExtension(configPath, ".json .exe .tar.gz"); err != nil {
			b.Fatalf("create extension config: %v", err)
		}
	} else if err := os.WriteFile(configPath, []byte("{}"), 0o600); err != nil {
		b.Fatalf("create empty extension config: %v", err)
	}

	const dirs = 10
	for i := 0; i < dirs; i++ {
		dir := filepath.Join(root, fmt.Sprintf("dir_%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatalf("create directory: %v", err)
		}
	}

	suffixes := []string{".txt", ".json", ".go", ".exe", ".tar.gz", ""}
	excluded := map[string]bool{
		".json":   true,
		".exe":    true,
		".tar.gz": true,
	}

	expected := 0
	for i := 0; i < files; i++ {
		ext := suffixes[i%len(suffixes)]
		name := fmt.Sprintf("file_%05d%s", i, ext)
		path := filepath.Join(root, fmt.Sprintf("dir_%02d", i%dirs), name)

		if err := os.WriteFile(path, []byte("benchmark"), 0o600); err != nil {
			b.Fatalf("create file: %v", err)
		}

		if !withExclusions || !excluded[ext] {
			expected++
		}
	}

	return root, configPath, expected
}

func BenchmarkWalkerWalk(b *testing.B) {
	sizes := []int{1000, 5000}
	scenarios := []struct {
		name           string
		withExclusions bool
	}{
		{name: "exclusions_disabled", withExclusions: false},
		{name: "exclusions_enabled", withExclusions: true},
	}

	for _, size := range sizes {
		for _, scenario := range scenarios {
			name := fmt.Sprintf("files=%d/%s", size, scenario.name)
			b.Run(name, func(b *testing.B) {
				root, configPath, expected := buildBenchmarkTree(b, size, scenario.withExclusions)
				w := New(root, configPath)

				paths, err := w.Walk()
				if err != nil {
					b.Fatalf("warmup walk: %v", err)
				}
				if len(paths) != expected {
					b.Fatalf("warmup walk returned %d files, want %d", len(paths), expected)
				}

				b.ReportAllocs()
				b.ResetTimer()

				start := time.Now()
				for i := 0; i < b.N; i++ {
					paths, err = w.Walk()
					if err != nil {
						b.Fatalf("walk: %v", err)
					}
					if len(paths) != expected {
						b.Fatalf("walk returned %d files, want %d", len(paths), expected)
					}
				}
				elapsed := time.Since(start)

				b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N)/float64(size), "ns/file")
				b.ReportMetric(float64(b.N)*float64(size)/elapsed.Seconds(), "files/s")
				b.ReportMetric(float64(expected), "files_found")
			})
		}
	}
}
