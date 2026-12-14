package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/preview"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeStorage struct {
	downloadData []byte
	uploadedKey  string
	uploadedSize int64
	uploadedType string
	uploadCalls  int
}

func (f *fakeStorage) Upload(_ context.Context, key string, r io.Reader, size int64, contentType string) error {
	f.uploadCalls++
	f.uploadedKey = key
	f.uploadedSize = size
	f.uploadedType = contentType
	_, _ = io.ReadAll(r)
	return nil
}

func (f *fakeStorage) Download(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(f.downloadData)), nil
}

func (f *fakeStorage) GetPresignedUploadURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}

func (f *fakeStorage) GetPresignedDownloadURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}

func (f *fakeStorage) Delete(context.Context, string) error {
	return nil
}

type fakeRepo struct {
	updatedID  uuid.UUID
	previewKey string
	updateCnt  int
}

func (f *fakeRepo) Create(context.Context, *domain.File) error                { return nil }
func (f *fakeRepo) GetByID(context.Context, uuid.UUID) (*domain.File, error)  { return nil, nil }
func (f *fakeRepo) UpdateStatus(context.Context, uuid.UUID, domain.FileStatus) error { return nil }
func (f *fakeRepo) SoftDelete(context.Context, uuid.UUID) error               { return nil }
func (f *fakeRepo) UpdateThumbnailKey(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeRepo) UpdateOCRText(context.Context, uuid.UUID, string) error    { return nil }
func (f *fakeRepo) UpdatePreviewKey(_ context.Context, id uuid.UUID, previewKey string) error {
	f.updateCnt++
	f.updatedID = id
	f.previewKey = previewKey
	return nil
}

type fakeProducer struct {
	topic   string
	key     string
	payload any
	calls   int
}

func (f *fakeProducer) Publish(_ context.Context, topic, key string, payload any) error {
	f.calls++
	f.topic = topic
	f.key = key
	f.payload = payload
	return nil
}

func (f *fakeProducer) Close() {}

type fakePreviewGenerator struct {
	res *preview.Result
	err error
}

func (f *fakePreviewGenerator) Generate(context.Context, io.Reader, string) (*preview.Result, error) {
	return f.res, f.err
}

func TestPreviewWorker_ProcessEvent_Success(t *testing.T) {
	fileID := uuid.New()
	eventBytes, _ := json.Marshal(domain.FileUploadedEvent{
		FileID:    fileID,
		ObjectKey: "uploads/test.jpg",
		MimeType:  "image/jpeg",
	})

	fs := &fakeStorage{downloadData: []byte("raw-image")}
	fr := &fakeRepo{}
	fp := &fakeProducer{}
	fg := &fakePreviewGenerator{
		res: &preview.Result{
			Reader:      strings.NewReader("jpeg-bytes"),
			Size:        10,
			ContentType: "image/jpeg",
		},
	}

	w := NewPreviewWorker(fs, fr, fg, fp, "file.preview.done")
	if err := w.ProcessEvent(context.Background(), "file.uploaded", nil, eventBytes); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantKey := "previews/" + fileID.String() + "/page-1.jpg"
	if fs.uploadCalls != 1 || fs.uploadedKey != wantKey || fs.uploadedType != "image/jpeg" {
		t.Fatalf("unexpected upload: calls=%d key=%s type=%s", fs.uploadCalls, fs.uploadedKey, fs.uploadedType)
	}
	if fr.updateCnt != 1 || fr.updatedID != fileID || fr.previewKey != wantKey {
		t.Fatalf("unexpected repo update: cnt=%d id=%s key=%s", fr.updateCnt, fr.updatedID, fr.previewKey)
	}
	if fp.calls != 1 || fp.topic != "file.preview.done" {
		t.Fatalf("unexpected publish: calls=%d topic=%s", fp.calls, fp.topic)
	}
}

func TestPreviewWorker_ProcessEvent_UnsupportedSkipped(t *testing.T) {
	fileID := uuid.New()
	eventBytes, _ := json.Marshal(domain.FileUploadedEvent{
		FileID:    fileID,
		ObjectKey: "uploads/test.bin",
		MimeType:  "application/octet-stream",
	})

	fs := &fakeStorage{downloadData: []byte("raw-bytes")}
	fr := &fakeRepo{}
	fp := &fakeProducer{}
	fg := &fakePreviewGenerator{err: preview.ErrUnsupported}

	w := NewPreviewWorker(fs, fr, fg, fp, "file.preview.done")
	if err := w.ProcessEvent(context.Background(), "file.uploaded", nil, eventBytes); err != nil {
		t.Fatalf("expected nil error on unsupported mime, got %v", err)
	}

	if fs.uploadCalls != 0 {
		t.Fatalf("expected 0 uploads, got %d", fs.uploadCalls)
	}
	if fr.updateCnt != 0 {
		t.Fatalf("expected 0 repo updates, got %d", fr.updateCnt)
	}
	if fp.calls != 0 {
		t.Fatalf("expected 0 publishes, got %d", fp.calls)
	}
}
