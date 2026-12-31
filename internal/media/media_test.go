package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

func TestValidateKey(t *testing.T) {
	for _, good := range []string{
		"originals/ab/0193f.jpg",
		"thumbs/00/photo-1_a.png",
	} {
		if err := ValidateKey(good); err != nil {
			t.Errorf("ValidateKey(%q) unexpected error: %v", good, err)
		}
	}
	for _, bad := range []string{
		"",
		"/etc/passwd",
		"../secret",
		"originals/../secret",
		"originals/./a.jpg",
		"originals//a.jpg",
		"originals/",
		"originals\\a.jpg",
		"originals/bad name.jpg",
		"originals/bad\x00.jpg",
	} {
		if err := ValidateKey(bad); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ValidateKey(%q) = %v, want ErrInvalidKey", bad, err)
		}
	}
}

func TestLocalBlobStoreCRUD(t *testing.T) {
	ctx := context.Background()
	bs, err := NewLocalBlobStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalBlobStore: %v", err)
	}

	key := "originals/ab/test.bin"
	exists, err := bs.Exists(ctx, key)
	if err != nil || exists {
		t.Fatalf("Exists before put = %v, %v", exists, err)
	}

	payload := []byte("coffee-image-bytes")
	n, err := bs.Put(ctx, key, bytes.NewReader(payload))
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("Put = %d, %v", n, err)
	}

	exists, err = bs.Exists(ctx, key)
	if err != nil || !exists {
		t.Fatalf("Exists after put = %v, %v", exists, err)
	}

	rc, err := bs.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("Open bytes = %q, err = %v", got, err)
	}

	if err := bs.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Delete is idempotent.
	if err := bs.Delete(ctx, key); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := bs.Open(ctx, key); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("Open after delete = %v, want ErrBlobNotFound", err)
	}
	if _, err := bs.Open(ctx, "../escape"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Open traversal = %v, want ErrInvalidKey", err)
	}
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 120, G: 80, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestProcessPhoto(t *testing.T) {
	t.Run("small PNG keeps original dimensions and creates jpeg thumb", func(t *testing.T) {
		raw := makeTestPNG(t, 200, 100)
		res, err := ProcessPhoto(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("ProcessPhoto PNG: %v", err)
		}
		if res.MIMEType != "image/png" || res.Ext != "png" {
			t.Errorf("mime/ext = %q/%q, want image/png/png", res.MIMEType, res.Ext)
		}
		if res.Width != 200 || res.Height != 100 {
			t.Errorf("dims = %dx%d, want 200x100", res.Width, res.Height)
		}
		thumbCfg, format, err := image.DecodeConfig(bytes.NewReader(res.ThumbBytes))
		if err != nil {
			t.Fatalf("decode thumb: %v", err)
		}
		if format != "jpeg" || thumbCfg.Width != 200 || thumbCfg.Height != 100 {
			t.Errorf("thumb = %s %dx%d, want jpeg 200x100", format, thumbCfg.Width, thumbCfg.Height)
		}
	})

	t.Run("large JPEG downscales preserving aspect ratio", func(t *testing.T) {
		raw := makeTestJPEG(t, 1280, 640)
		res, err := ProcessPhoto(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("ProcessPhoto JPEG: %v", err)
		}
		if res.MIMEType != "image/jpeg" || res.Ext != "jpg" {
			t.Errorf("mime/ext = %q/%q, want image/jpeg/jpg", res.MIMEType, res.Ext)
		}
		thumbCfg, format, err := image.DecodeConfig(bytes.NewReader(res.ThumbBytes))
		if err != nil {
			t.Fatalf("decode thumb: %v", err)
		}
		if format != "jpeg" || thumbCfg.Width != 640 || thumbCfg.Height != 320 {
			t.Errorf("thumb = %s %dx%d, want jpeg 640x320", format, thumbCfg.Width, thumbCfg.Height)
		}
	})

	t.Run("rejects non-image bytes", func(t *testing.T) {
		if _, err := ProcessPhoto(bytes.NewReader([]byte("<html>not an image</html>"))); !errors.Is(err, ErrUnsupportedMediaType) {
			t.Errorf("err = %v, want ErrUnsupportedMediaType", err)
		}
	})

	t.Run("rejects oversized payload", func(t *testing.T) {
		big := make([]byte, MaxPhotoBytes+1)
		if _, err := ProcessPhoto(bytes.NewReader(big)); !errors.Is(err, ErrImageTooLarge) {
			t.Errorf("err = %v, want ErrImageTooLarge", err)
		}
	})
}
