package screenshot

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestWritePngToClipboardCancelledBeforeWrite(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	err := WritePngToClipboardForGeneration(buf.Bytes(), 1, func() uint64 { return 2 })
	if !errors.Is(err, ErrClipboardCancelled) {
		t.Fatalf("expected ErrClipboardCancelled, got %v", err)
	}
}

// TestWritePngToClipboardRoundTrip writes a small PNG to the clipboard and
// reads it back through the same package. It modifies the system clipboard,
// so it only runs when ONESNAP_CLIPBOARD_TEST=1 to avoid clobbering the
// clipboard of interactive users and CI sessions.
func TestWritePngToClipboardRoundTrip(t *testing.T) {
	if os.Getenv("ONESNAP_CLIPBOARD_TEST") != "1" {
		t.Skip("set ONESNAP_CLIPBOARD_TEST=1 to run the clipboard round-trip test")
	}

	// 8x4 image: left half red, right half blue.
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 4 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	if err := WritePngToClipboard(buf.Bytes()); err != nil {
		t.Fatalf("WritePngToClipboard failed: %v", err)
	}

	result, err := GetClipboardImage()
	if err != nil {
		t.Fatalf("GetClipboardImage failed after write: %v", err)
	}
	if result.Width != 8 || result.Height != 4 {
		t.Fatalf("clipboard round-trip size = %dx%d, want 8x4", result.Width, result.Height)
	}

	raw, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		t.Fatalf("decode returned data: %v", err)
	}
	back, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode returned png: %v", err)
	}
	r, g, b, _ := back.At(1, 1).RGBA()
	if r>>8 < 200 || g>>8 > 50 || b>>8 > 50 {
		t.Errorf("top-left pixel = (%d,%d,%d), want red", r>>8, g>>8, b>>8)
	}
	r, g, b, _ = back.At(6, 1).RGBA()
	if b>>8 < 200 || r>>8 > 50 || g>>8 > 50 {
		t.Errorf("top-right pixel = (%d,%d,%d), want blue", r>>8, g>>8, b>>8)
	}
}
