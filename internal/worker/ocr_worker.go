package worker

import (
	"context"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/ocr"
	"file-upload-service/internal/queue"
	"file-upload-service/internal/repository"
	"file-upload-service/internal/storage"
	"fmt"
	"log"
	"strings"
	"time"
)

// OCRWorker extracts text from uploaded image files via OCR and persists the result.
type OCRWorker struct {
	storage   storage.Storage
	repo      repository.FileRepository
	extractor ocr.Extractor
	producer  queue.EventProducer
	doneTopic string
}

// NewOCRWorker creates a new OCRWorker with all required dependencies injected.
func NewOCRWorker(
	s storage.Storage,
	r repository.FileRepository,
	e ocr.Extractor,
	p queue.EventProducer,
	doneTopic string,
) *OCRWorker {
	return &OCRWorker{
		storage:   s,
		repo:      r,
		extractor: e,
		producer:  p,
		doneTopic: doneTopic,
	}
}

// ProcessEvent handles a FileUploadedEvent from Kafka.
// It downloads the file, runs OCR, saves the extracted text to the database,
// and publishes a FileOcrDoneEvent on completion.
func (w *OCRWorker) ProcessEvent(ctx context.Context, topic string, key []byte, value []byte) error {
	event, err := queue.UnmarshalEvent[domain.FileUploadedEvent](value)
	if err != nil {
		return fmt.Errorf("unmarshal FileUploadedEvent: %w", err)
	}

	// Only process image MIME types — skip documents, videos, etc.
	if !strings.HasPrefix(event.MimeType, "image/") {
		log.Printf("[OCRWorker] Skipping non-image file: %s (mime=%s)", event.FileID, event.MimeType)
		return nil
	}

	log.Printf("[OCRWorker] Extracting text for fileID=%s key=%s", event.FileID, event.ObjectKey)

	stream, err := w.storage.Download(ctx, event.ObjectKey)
	if err != nil {
		return fmt.Errorf("download from storage: %w", err)
	}
	defer stream.Close()

	result, err := w.extractor.Extract(ctx, stream, event.MimeType)
	if err != nil {
		return fmt.Errorf("extract OCR text: %w", err)
	}

	if err := w.repo.UpdateOCRText(ctx, event.FileID, result.Text); err != nil {
		return fmt.Errorf("update ocr text in repository: %w", err)
	}

	log.Printf("[OCRWorker] OCR done for fileID=%s, text length=%d chars", event.FileID, len(result.Text))

	// Publish downstream event — log warning on failure (non-fatal)
	doneEvent := domain.FileOcrDoneEvent{
		FileID:    event.FileID,
		OcrText:   result.Text,
		Timestamp: time.Now(),
	}
	if err := w.producer.Publish(ctx, w.doneTopic, event.FileID.String(), doneEvent); err != nil {
		log.Printf("[OCRWorker] Warning: failed to publish ocr.done event: %v", err)
	}

	return nil
}
