// Package library provides screenshot history scanning and management
package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// LibraryImage represents a screenshot in the library
type LibraryImage struct {
	Filepath     string `json:"filepath"`
	Filename     string `json:"filename"`
	ModifiedDate string `json:"modifiedDate"`
	Thumbnail    string `json:"thumbnail"` // Base64 encoded PNG
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

// ScanOptions configures the folder scan behavior
type ScanOptions struct {
	ThumbnailWidth  int // Max thumbnail width (default: 160)
	ThumbnailHeight int // Max thumbnail height (default: 120)
	MaxFiles        int // Max files to scan (0 = unlimited, default: 500)
}

// DefaultScanOptions returns sensible defaults for scanning
func DefaultScanOptions() ScanOptions {
	return ScanOptions{
		ThumbnailWidth:  160,
		ThumbnailHeight: 120,
		MaxFiles:        500,
	}
}

// supportedExtensions defines which image formats are supported
var supportedExtensions = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
}

// ScanFolder scans a directory for image files and returns a list of LibraryImage
// sorted by modified date (newest first). Creates folder if it doesn't exist.
func ScanFolder(folderPath string, opts ScanOptions) ([]LibraryImage, error) {
	return ScanFolderContext(context.Background(), folderPath, opts)
}

// ScanFolderContext is ScanFolder with cancellation. A new scan can cancel an
// older one so stale thumbnail work never blocks the latest library request.
func ScanFolderContext(ctx context.Context, folderPath string, opts ScanOptions) ([]LibraryImage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if folderPath == "" {
		return nil, fmt.Errorf("folder path is empty")
	}

	// Auto-create folder if not exists (per design decision)
	info, err := os.Stat(folderPath)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(folderPath, 0755); err != nil {
			return nil, fmt.Errorf("failed to create folder: %w", err)
		}
		return []LibraryImage{}, nil // Empty list for newly created folder
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat folder: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory: %s", folderPath)
	}

	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	// ReadDir returns entries in filename order. Keep that order for time ties.
	var candidates []os.FileInfo
	for _, entry := range entries {
		if entry.IsDir() || !supportedExtensions[strings.ToLower(filepath.Ext(entry.Name()))] {
			continue
		}
		info, err := entry.Info()
		if err == nil {
			candidates = append(candidates, info)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].ModTime().After(candidates[j].ModTime())
	})

	// Work in bounded batches so corrupt files do not force thumbnail generation
	// for the entire folder after MaxFiles successful images have been found.
	const batchSize = 32
	const workerCount = 4
	var images []LibraryImage
	for start := 0; start < len(candidates); start += batchSize {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := start + batchSize
		if end > len(candidates) {
			end = len(candidates)
		}
		batch := scanThumbnailBatch(ctx, folderPath, candidates[start:end], opts, workerCount)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, image := range batch {
			images = append(images, image)
			if opts.MaxFiles > 0 && len(images) >= opts.MaxFiles {
				return images, nil
			}
		}
	}

	return images, nil
}

// scanThumbnailBatch generates thumbnails with a fixed worker pool and returns
// successful results in the original candidate order.
func scanThumbnailBatch(ctx context.Context, folderPath string, candidates []os.FileInfo, opts ScanOptions, workerCount int) []LibraryImage {
	type indexedImage struct {
		index int
		image LibraryImage
	}
	results := make([]LibraryImage, len(candidates))
	valid := make([]bool, len(candidates))
	jobs := make(chan int)
	completed := make(chan indexedImage, len(candidates))

	var wg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					continue
				}
				info := candidates[index]
				fullPath := filepath.Join(folderPath, info.Name())
				thumb, width, height, err := GenerateThumbnail(fullPath, opts.ThumbnailWidth, opts.ThumbnailHeight)
				if err != nil {
					continue
				}
				completed <- indexedImage{
					index: index,
					image: LibraryImage{
						Filepath:     fullPath,
						Filename:     info.Name(),
						ModifiedDate: info.ModTime().Format(time.RFC3339),
						Thumbnail:    thumb,
						Width:        width,
						Height:       height,
					},
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for index := range candidates {
			if ctx.Err() != nil {
				return
			}
			jobs <- index
		}
	}()
	go func() {
		wg.Wait()
		close(completed)
	}()
	for result := range completed {
		results[result.index] = result.image
		valid[result.index] = true
	}

	images := make([]LibraryImage, 0, len(candidates))
	for index, image := range results {
		if valid[index] {
			images = append(images, image)
		}
	}
	return images
}

// DeleteImage removes an image file from disk
// Returns error if file doesn't exist or can't be deleted
func DeleteImage(filepath string) error {
	if filepath == "" {
		return fmt.Errorf("filepath is empty")
	}
	return os.Remove(filepath)
}
