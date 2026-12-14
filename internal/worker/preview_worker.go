package worker

import (
	"context"
	"errors"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/preview"
	"file-upload-service/internal/queue"
	"file-upload-service/internal/repository"
	"file-upload-service/internal/storage"
	"fmt"
	"log"
	"time"
)

// PreviewWorker generates preview images for uploaded files and persists the preview key.
type PreviewWorker struct {
	storage   storage.Storage
	repo      repository.FileRepository
	generator preview.Generator
	producer  queue.EventProducer
	doneTopic string
}

// NewPreviewWorker creates a new PreviewWorker with all required dependencies injected.
func NewPreviewWorker(
	s storage.Storage,
	r repository.FileRepository,
	g preview.Generator,
	p queue.EventProducer,
	doneTopic string,
) *PreviewWorker {
	return &PreviewWorker{
		storage:   s,
		repo:      r,
		generator: g,
		producer:  p,
		doneTopic: doneTopic,
	}
}

// ProcessEvent handles a FileUploadedEvent from Kafka.
// It downloads the original file, generates a preview JPEG, uploads it to MinIO,
// updates preview_key in PostgreSQL, and publishes a FilePreviewDoneEvent.
func (w *PreviewWorker) ProcessEvent(ctx context.Context, topic string, key []byte, value []byte) error {
	event, err := queue.UnmarshalEvent[domain.FileUploadedEvent](value)
	if err != nil {
		return fmt.Errorf("unmarshal FileUploadedEvent: %w", err)
	}

	log.Printf("[PreviewWorker] Processing fileID=%s mime=%s", event.FileID, event.MimeType)

	stream, err := w.storage.Download(ctx, event.ObjectKey)
	if err != nil {
		return fmt.Errorf("download from storage: %w", err)
	}
	defer stream.Close()

	res, err := w.generator.Generate(ctx, stream, event.MimeType)
	if err != nil {
		if errors.Is(err, preview.ErrUnsupported) {
			log.Printf("[PreviewWorker] Skipping unsupported file: %s (mime=%s)", event.FileID, event.MimeType)
			return nil
		}
		return fmt.Errorf("generate preview: %w", err)
	}

	previewKey := fmt.Sprintf("previews/%s/page-1.jpg", event.FileID.String())
	if err := w.storage.Upload(ctx, previewKey, res.Reader, res.Size, res.ContentType); err != nil {
		return fmt.Errorf("upload preview to storage: %w", err)
	}

	if err := w.repo.UpdatePreviewKey(ctx, event.FileID, previewKey); err != nil {
		return fmt.Errorf("update preview key in repository: %w", err)
	}

	log.Printf("[PreviewWorker] Preview created for fileID=%s key=%s", event.FileID, previewKey)

	doneEvent := domain.FilePreviewDoneEvent{
		FileID:     event.FileID,
		PreviewKey: previewKey,
		Timestamp:  time.Now(),
	}
	if err := w.producer.Publish(ctx, w.doneTopic, event.FileID.String(), doneEvent); err != nil {
		log.Printf("[PreviewWorker] Warning: failed to publish preview.done event: %v", err)
	}

	return nil
}
