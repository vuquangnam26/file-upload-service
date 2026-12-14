package preview

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"io"

	"github.com/disintegration/imaging"
)

type imageGenerator struct {
	maxWidth  int
	maxHeight int
}

func newImageGenerator(maxWidth, maxHeight int) Generator {
	return &imageGenerator{
		maxWidth:  maxWidth,
		maxHeight: maxHeight,
	}
}

func (g *imageGenerator) Generate(ctx context.Context, r io.Reader, mimeType string) (*Result, error) {
	src, err := imaging.Decode(r, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("preview.image: decode image: %w", err)
	}

	// Fit inside maxWidth x maxHeight while preserving aspect ratio (no cropping).
	resized := imaging.Fit(src, g.maxWidth, g.maxHeight, imaging.Lanczos)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 80}); err != nil {
		return nil, fmt.Errorf("preview.image: encode jpeg: %w", err)
	}

	return &Result{
		Reader:      &buf,
		Size:        int64(buf.Len()),
		ContentType: "image/jpeg",
	}, nil
}
