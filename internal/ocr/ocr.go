package ocr

import (
	"context"
	"io"
)

// ExtractResult holds the OCR extraction output.
type ExtractResult struct {
	Text string
}

// Extractor is the interface for OCR text extraction.
// Follows DIP: OCRWorker depends on this interface, not on a concrete implementation.
type Extractor interface {
	Extract(ctx context.Context, r io.Reader, mimeType string) (*ExtractResult, error)
}
