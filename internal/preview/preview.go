package preview

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

// ErrUnsupported indicates the file MIME type is not supported for preview generation.
var ErrUnsupported = errors.New("preview: unsupported mime type")

// Result holds the generated preview image stream and metadata.
type Result struct {
	Reader      io.Reader
	Size        int64
	ContentType string
}

// Generator generates a preview image for a supported file stream.
type Generator interface {
	Generate(ctx context.Context, r io.Reader, mimeType string) (*Result, error)
}

// Config configures the preview generator dispatcher and underlying tools.
type Config struct {
	MaxWidth  int
	MaxHeight int
	Timeout   time.Duration
	FFmpeg    string
	Pdftoppm  string
}

type dispatcher struct {
	image Generator
	pdf   Generator
	video Generator
}

// NewGenerator creates a MIME-type dispatching preview Generator.
func NewGenerator(cfg Config) Generator {
	if cfg.MaxWidth <= 0 {
		cfg.MaxWidth = 1280
	}
	if cfg.MaxHeight <= 0 {
		cfg.MaxHeight = 720
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 120 * time.Second
	}
	if cfg.FFmpeg == "" {
		cfg.FFmpeg = "ffmpeg"
	}
	if cfg.Pdftoppm == "" {
		cfg.Pdftoppm = "pdftoppm"
	}

	return &dispatcher{
		image: newImageGenerator(cfg.MaxWidth, cfg.MaxHeight),
		pdf:   newPDFGenerator(cfg.Pdftoppm, cfg.MaxWidth, cfg.Timeout),
		video: newVideoGenerator(cfg.FFmpeg, cfg.MaxWidth, cfg.Timeout),
	}
}

func (d *dispatcher) Generate(ctx context.Context, r io.Reader, mimeType string) (*Result, error) {
	// Normalize MIME type (strip parameters such as "; charset=utf-8").
	mime := strings.ToLower(strings.TrimSpace(strings.SplitN(mimeType, ";", 2)[0]))

	switch mime {
	case "image/jpeg", "image/jpg", "image/png", "image/gif":
		return d.image.Generate(ctx, r, mime)
	case "application/pdf":
		return d.pdf.Generate(ctx, r, mime)
	default:
		if strings.HasPrefix(mime, "video/") {
			return d.video.Generate(ctx, r, mime)
		}
		return nil, ErrUnsupported
	}
}
