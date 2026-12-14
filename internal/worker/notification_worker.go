package worker

import (
	"context"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/notification"
	"file-upload-service/internal/queue"
	"file-upload-service/internal/repository"
	"fmt"
	"log"

	"github.com/google/uuid"
)

// NotificationTopics holds the Kafka topic names consumed by NotificationWorker.
type NotificationTopics struct {
	FileScanned   string
	ThumbnailDone string
	OCRDone       string
	PreviewDone   string
}

// NotificationWorker consumes processing completion events and delivers notifications
// to connected clients and/or via email.
type NotificationWorker struct {
	repo     repository.FileRepository
	notifier notification.Notifier
	topics   NotificationTopics
}

// NewNotificationWorker creates a new NotificationWorker with all dependencies injected.
func NewNotificationWorker(
	repo repository.FileRepository,
	notifier notification.Notifier,
	topics NotificationTopics,
) *NotificationWorker {
	return &NotificationWorker{
		repo:     repo,
		notifier: notifier,
		topics:   topics,
	}
}

// ProcessEvent dispatches an incoming Kafka event to the appropriate notification builder.
func (w *NotificationWorker) ProcessEvent(ctx context.Context, topic string, _ []byte, value []byte) error {
	var msg notification.Message

	switch topic {
	case w.topics.FileScanned:
		ev, err := queue.UnmarshalEvent[domain.FileScannedEvent](value)
		if err != nil {
			return fmt.Errorf("unmarshal FileScannedEvent: %w", err)
		}
		summary := "Virus scan passed: file is clean"
		if ev.Status == domain.FileStatusInfected {
			summary = fmt.Sprintf("Security alert: virus detected (%s)", ev.VirusName)
		}
		msg = notification.Message{
			Type:      "file.scanned",
			FileID:    ev.FileID,
			Status:    string(ev.Status),
			Summary:   summary,
			Timestamp: ev.Timestamp,
		}
		if ev.VirusName != "" {
			msg.Data = map[string]any{"virus_name": ev.VirusName}
		}

	case w.topics.ThumbnailDone:
		ev, err := queue.UnmarshalEvent[domain.FileThumbnailDoneEvent](value)
		if err != nil {
			return fmt.Errorf("unmarshal FileThumbnailDoneEvent: %w", err)
		}
		msg = notification.Message{
			Type:      "file.thumbnail.done",
			FileID:    ev.FileID,
			Summary:   "Thumbnail generated",
			Data:      map[string]any{"thumbnail_key": ev.ThumbnailKey},
			Timestamp: ev.Timestamp,
		}

	case w.topics.OCRDone:
		ev, err := queue.UnmarshalEvent[domain.FileOcrDoneEvent](value)
		if err != nil {
			return fmt.Errorf("unmarshal FileOcrDoneEvent: %w", err)
		}
		msg = notification.Message{
			Type:      "file.ocr.done",
			FileID:    ev.FileID,
			Summary:   fmt.Sprintf("OCR completed (%d chars extracted)", len(ev.OcrText)),
			Data:      map[string]any{"text_length": len(ev.OcrText)},
			Timestamp: ev.Timestamp,
		}

	case w.topics.PreviewDone:
		ev, err := queue.UnmarshalEvent[domain.FilePreviewDoneEvent](value)
		if err != nil {
			return fmt.Errorf("unmarshal FilePreviewDoneEvent: %w", err)
		}
		msg = notification.Message{
			Type:      "file.preview.done",
			FileID:    ev.FileID,
			Summary:   "Preview generated",
			Data:      map[string]any{"preview_key": ev.PreviewKey},
			Timestamp: ev.Timestamp,
		}

	default:
		log.Printf("[NotificationWorker] Ignoring unknown topic: %s", topic)
		return nil
	}

	recipient := w.enrichFromRepo(ctx, msg.FileID, &msg)

	if err := w.notifier.Notify(ctx, recipient, msg); err != nil {
		// Notification delivery failure is logged as a warning so it doesn't stall the consumer.
		log.Printf("[NotificationWorker] Warning: failed to deliver %s for fileID=%s: %v", msg.Type, msg.FileID, err)
	} else {
		log.Printf("[NotificationWorker] Delivered %s for fileID=%s (recipient=%q)", msg.Type, msg.FileID, recipient)
	}

	return nil
}

func (w *NotificationWorker) enrichFromRepo(ctx context.Context, fileID uuid.UUID, msg *notification.Message) string {
	file, err := w.repo.GetByID(ctx, fileID)
	if err != nil || file == nil {
		return ""
	}
	msg.FileName = file.OriginalName
	return file.UploadedBy
}
