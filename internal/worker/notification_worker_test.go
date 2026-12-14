package worker

import (
	"context"
	"encoding/json"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/notification"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeNotifRepo struct {
	file *domain.File
}

func (f *fakeNotifRepo) Create(context.Context, *domain.File) error                { return nil }
func (f *fakeNotifRepo) GetByID(context.Context, uuid.UUID) (*domain.File, error)  { return f.file, nil }
func (f *fakeNotifRepo) UpdateStatus(context.Context, uuid.UUID, domain.FileStatus) error { return nil }
func (f *fakeNotifRepo) SoftDelete(context.Context, uuid.UUID) error               { return nil }
func (f *fakeNotifRepo) UpdateThumbnailKey(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeNotifRepo) UpdateOCRText(context.Context, uuid.UUID, string) error    { return nil }
func (f *fakeNotifRepo) UpdatePreviewKey(context.Context, uuid.UUID, string) error { return nil }

type captureNotifier struct {
	recipient string
	msg       notification.Message
	calls     int
}

func (c *captureNotifier) Notify(_ context.Context, recipient string, msg notification.Message) error {
	c.calls++
	c.recipient = recipient
	c.msg = msg
	return nil
}

func TestNotificationWorker_ProcessEvent_AllTopics(t *testing.T) {
	fileID := uuid.New()
	repo := &fakeNotifRepo{
		file: &domain.File{
			ID:           fileID,
			OriginalName: "report.pdf",
			UploadedBy:   "alice@example.com",
		},
	}
	topics := NotificationTopics{
		FileScanned:   "file.scanned",
		ThumbnailDone: "file.thumbnail.done",
		OCRDone:       "file.ocr.done",
		PreviewDone:   "file.preview.done",
	}

	tests := []struct {
		name      string
		topic     string
		payload   any
		wantType  string
		wantState string
	}{
		{
			name:  "scanned infected",
			topic: "file.scanned",
			payload: domain.FileScannedEvent{
				FileID:    fileID,
				Status:    domain.FileStatusInfected,
				VirusName: "Eicar-Test-Signature",
				Timestamp: time.Now(),
			},
			wantType:  "file.scanned",
			wantState: "infected",
		},
		{
			name:  "thumbnail done",
			topic: "file.thumbnail.done",
			payload: domain.FileThumbnailDoneEvent{
				FileID:       fileID,
				ThumbnailKey: "thumbnails/1.jpg",
				Timestamp:    time.Now(),
			},
			wantType: "file.thumbnail.done",
		},
		{
			name:  "ocr done",
			topic: "file.ocr.done",
			payload: domain.FileOcrDoneEvent{
				FileID:    fileID,
				OcrText:   "hello",
				Timestamp: time.Now(),
			},
			wantType: "file.ocr.done",
		},
		{
			name:  "preview done",
			topic: "file.preview.done",
			payload: domain.FilePreviewDoneEvent{
				FileID:     fileID,
				PreviewKey: "previews/1/page-1.jpg",
				Timestamp:  time.Now(),
			},
			wantType: "file.preview.done",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cap := &captureNotifier{}
			w := NewNotificationWorker(repo, cap, topics)
			raw, _ := json.Marshal(tc.payload)
			if err := w.ProcessEvent(context.Background(), tc.topic, nil, raw); err != nil {
				t.Fatalf("ProcessEvent failed: %v", err)
			}
			if cap.calls != 1 {
				t.Fatalf("expected 1 notify call, got %d", cap.calls)
			}
			if cap.recipient != "alice@example.com" {
				t.Fatalf("expected recipient alice@example.com, got %q", cap.recipient)
			}
			if cap.msg.Type != tc.wantType || cap.msg.FileName != "report.pdf" {
				t.Fatalf("unexpected message: %+v", cap.msg)
			}
			if tc.wantState != "" && cap.msg.Status != tc.wantState {
				t.Fatalf("expected status %q, got %q", tc.wantState, cap.msg.Status)
			}
		})
	}
}
