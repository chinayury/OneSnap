package library

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestPNG(t *testing.T, path string, modTime time.Time) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 128, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func TestScanFolderContextPreservesOrderAndLimit(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 40; i++ {
		writeTestPNG(t, filepath.Join(dir, fmt.Sprintf("shot-%02d.png", i)), base.Add(time.Duration(i)*time.Minute))
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.png"), []byte("not-an-image"), 0o644); err != nil {
		t.Fatal(err)
	}
	corruptTime := base.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "corrupt.png"), corruptTime, corruptTime); err != nil {
		t.Fatal(err)
	}

	opts := DefaultScanOptions()
	opts.MaxFiles = 10
	images, err := ScanFolderContext(context.Background(), dir, opts)
	if err != nil {
		t.Fatalf("ScanFolderContext failed: %v", err)
	}
	if len(images) != 10 {
		t.Fatalf("got %d images, want 10", len(images))
	}
	for i, img := range images {
		want := fmt.Sprintf("shot-%02d.png", 39-i)
		if img.Filename != want {
			t.Fatalf("image %d = %q, want %q", i, img.Filename, want)
		}
		if img.Thumbnail == "" || img.Width != 32 || img.Height != 24 {
			t.Fatalf("invalid thumbnail metadata for %q: width=%d height=%d thumb=%d", img.Filename, img.Width, img.Height, len(img.Thumbnail))
		}
	}
}

func TestScanFolderContextCancellation(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "shot.png"), time.Now())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ScanFolderContext(ctx, dir, DefaultScanOptions()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
