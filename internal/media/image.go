package media

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
)

const (
	MaxPhotoBytes     = 15 << 20 // 15 MiB
	MaxImageDimension = 12000
	MaxImagePixels    = 50_000_000
	ThumbMaxDim       = 640
	ThumbJPEGQuality  = 82
)

// ProcessedPhoto holds validated original image bytes, a JPEG thumbnail, and metadata.
type ProcessedPhoto struct {
	OriginalBytes []byte
	ThumbBytes    []byte
	MIMEType      string
	Ext           string
	Width         int
	Height        int
	SizeBytes     int64
}

// ProcessPhoto validates an uploaded image (JPEG, PNG, GIF), enforces size/dimension
// limits, and builds an aspect-ratio-preserving JPEG thumbnail without upscaling.
func ProcessPhoto(r io.Reader) (*ProcessedPhoto, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxPhotoBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image upload: %w", err)
	}
	if len(data) == 0 {
		return nil, ErrInvalidImage
	}
	if len(data) > MaxPhotoBytes {
		return nil, ErrImageTooLarge
	}

	mime := http.DetectContentType(data)
	var ext string
	switch mime {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/gif":
		ext = "gif"
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMediaType, mime)
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrInvalidImage
	}
	if cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension || int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		return nil, ErrImageTooLarge
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}

	tw, th := fitBounds(cfg.Width, cfg.Height, ThumbMaxDim)
	var thumbImg image.Image
	if tw == cfg.Width && th == cfg.Height {
		thumbImg = img
	} else {
		thumbImg = resizeBilinear(img, tw, th)
	}

	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: ThumbJPEGQuality}); err != nil {
		return nil, fmt.Errorf("encode thumbnail jpeg: %w", err)
	}

	return &ProcessedPhoto{
		OriginalBytes: data,
		ThumbBytes:    thumbBuf.Bytes(),
		MIMEType:      mime,
		Ext:           ext,
		Width:         cfg.Width,
		Height:        cfg.Height,
		SizeBytes:     int64(len(data)),
	}, nil
}

func fitBounds(w, h, maxDim int) (int, int) {
	if w <= maxDim && h <= maxDim {
		return w, h
	}
	if w >= h {
		nh := int(math.Round(float64(h) * float64(maxDim) / float64(w)))
		if nh < 1 {
			nh = 1
		}
		return maxDim, nh
	}
	nw := int(math.Round(float64(w) * float64(maxDim) / float64(h)))
	if nw < 1 {
		nw = 1
	}
	return nw, maxDim
}

func resizeBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	if dstW == 0 || dstH == 0 || srcW == 0 || srcH == 0 {
		return dst
	}

	xRatio := float64(srcW) / float64(dstW)
	yRatio := float64(srcH) / float64(dstH)

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*yRatio - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		fy := sy - float64(y0)

		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*xRatio - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= srcW {
				x1 = srcW - 1
			}
			fx := sx - float64(x0)

			c00 := src.At(bounds.Min.X+x0, bounds.Min.Y+y0)
			c10 := src.At(bounds.Min.X+x1, bounds.Min.Y+y0)
			c01 := src.At(bounds.Min.X+x0, bounds.Min.Y+y1)
			c11 := src.At(bounds.Min.X+x1, bounds.Min.Y+y1)

			r00, g00, b00, a00 := c00.RGBA()
			r10, g10, b10, a10 := c10.RGBA()
			r01, g01, b01, a01 := c01.RGBA()
			r11, g11, b11, a11 := c11.RGBA()

			blend := func(v00, v10, v01, v11 uint32) uint8 {
				top := float64(v00)*(1-fx) + float64(v10)*fx
				bot := float64(v01)*(1-fx) + float64(v11)*fx
				val := (top*(1-fy) + bot*fy) / 257.0
				if val < 0 {
					return 0
				}
				if val > 255 {
					return 255
				}
				return uint8(val + 0.5)
			}

			dst.SetRGBA(x, y, color.RGBA{
				R: blend(r00, r10, r01, r11),
				G: blend(g00, g10, g01, g11),
				B: blend(b00, b10, b01, b11),
				A: blend(a00, a10, a01, a11),
			})
		}
	}
	return dst
}
