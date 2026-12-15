package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/queue"
	"file-upload-service/internal/repository"
	"file-upload-service/internal/storage"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MaxFileSize = 100 * 1024 * 1024 // 100 MB
)

var (
	ErrForbidden    = errors.New("access denied: insufficient permissions")
	ErrFileNotFound = errors.New("file not found")
)

// AllowedMIMETypes lists allowed upload MIME types
var AllowedMIMETypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"image/webp":      true,
	"application/pdf": true,
	"video/mp4":       true,
}

type UploadInput struct {
	Reader     io.Reader
	Filename   string
	Size       int64
	UploadedBy string
}
type UploadResult struct {
	File *domain.File
}
type FileService interface {
	Upload(ctx context.Context, input UploadInput) (*UploadResult, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.File, error)
	GetByIDAuthorized(ctx context.Context, id uuid.UUID, actorEmail string, actorRole domain.Role) (*domain.File, error)
	Delete(ctx context.Context, id uuid.UUID, actorEmail string, actorRole domain.Role) error
}
type fileService struct {
	storage  storage.Storage
	repo     repository.FileRepository
	bucket   string
	producer queue.EventProducer
	topic    string
}

// GetByID implements [FileService].
func (s *fileService) GetByID(ctx context.Context, id uuid.UUID) (*domain.File, error) {
	return s.repo.GetByID(ctx, id)
}

// GetByIDAuthorized returns file metadata only if actor is admin or owner.
func (s *fileService) GetByIDAuthorized(ctx context.Context, id uuid.UUID, actorEmail string, actorRole domain.Role) (*domain.File, error) {
	file, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	if !canAccessFile(file, actorEmail, actorRole) {
		return nil, ErrForbidden
	}
	return file, nil
}

// Delete removes the file object (and derived artifacts if present) from MinIO and soft-deletes DB metadata.
func (s *fileService) Delete(ctx context.Context, id uuid.UUID, actorEmail string, actorRole domain.Role) error {
	file, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrFileNotFound
		}
		return err
	}
	if !canAccessFile(file, actorEmail, actorRole) {
		return ErrForbidden
	}

	if err := s.storage.Delete(ctx, file.ObjectKey); err != nil {
		return fmt.Errorf("failed to delete object from storage: %w", err)
	}
	if file.ThumbnailKey != "" {
		if err := s.storage.Delete(ctx, file.ThumbnailKey); err != nil {
			log.Printf("[FileService] Warning: failed to delete thumbnail %s: %v", file.ThumbnailKey, err)
		}
	}
	if file.PreviewKey != "" {
		if err := s.storage.Delete(ctx, file.PreviewKey); err != nil {
			log.Printf("[FileService] Warning: failed to delete preview %s: %v", file.PreviewKey, err)
		}
	}

	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return fmt.Errorf("failed to soft-delete file: %w", err)
	}
	return nil
}

func canAccessFile(file *domain.File, actorEmail string, actorRole domain.Role) bool {
	if actorRole == domain.RoleAdmin {
		return true
	}
	return file.UploadedBy != "" && strings.EqualFold(file.UploadedBy, actorEmail)
}

// Upload implements [FileService].
func (s *fileService) Upload(ctx context.Context, input UploadInput) (*UploadResult, error) {
	if input.Size > MaxFileSize {
		return nil, fmt.Errorf("file too large: max %d MB", MaxFileSize/1024/1024)
	}
	// 2. Read first 512 bytes to detect MIME via Magic Bytes
	//    (Never trust client's Content-Type header)

	buf := make([]byte, 512)
	n, err := input.Reader.Read(buf)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("failed to read file header: %w", err)
	}
	detectedMIME := http.DetectContentType(buf[:n])
	// Strip parameters e.g. "text/plain; charset=utf-8" -> "text/plain"
	mimeType, _, _ := mime.ParseMediaType(detectedMIME)
	if !AllowedMIMETypes[mimeType] {
		return nil, fmt.Errorf("file type not allowed: %s", mimeType)
	}
	// 3. Reconstruct reader: concatenate the 512 bytes read with the remaining stream
	fullReader := io.MultiReader(bytes.NewReader(buf[:n]), input.Reader)
	// 4. Calculate SHA-256 Checksum in parallel with upload
	//    Use TeeReader to read once while writing to both MinIO and hasher
	hasher := sha256.New()
	tee := io.TeeReader(fullReader, hasher)
	// 5. Generate Object Key pattern: uploads/{yyyy}/{mm}/{dd}/{uuid}_{filename}
	fileID := uuid.New()
	now := time.Now()
	ext := getExtension(input.Filename)
	objectKey := fmt.Sprintf("uploads/%d/%02d/%02d/%s_%s%s",
		now.Year(), now.Month(), now.Day(),
		fileID.String(),
		sanitizeFilename(input.Filename),
		ext,
	)
	// 6. Upload to MinIO
	if err := s.storage.Upload(ctx, objectKey, tee, -1, mimeType); err != nil {
		return nil, fmt.Errorf("failed to upload to storage: %w", err)
	}

	// 7. Compute checksum after upload completes
	checksum := hex.EncodeToString(hasher.Sum(nil))
	// 8. Save metadata to PostgreSQL
	file := &domain.File{
		ID:           fileID,
		Name:         input.Filename,
		OriginalName: input.Filename,
		MimeType:     mimeType,
		Size:         input.Size,
		Bucket:       s.bucket,
		ObjectKey:    objectKey,
		Status:       domain.FileStatusUploaded,
		Checksum:     checksum,
		UploadedBy:   input.UploadedBy,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.repo.Create(ctx, file); err != nil {
		return nil, fmt.Errorf("failed to save file metadata: %w", err)
	}
	// 9. Publish "file.uploaded" event to Kafka
	event := domain.FileUploadedEvent{
		FileID:    file.ID,
		Bucket:    file.Bucket,
		ObjectKey: file.ObjectKey,
		MimeType:  file.MimeType,
		Size:      file.Size,
		Checksum:  file.Checksum,
		Timestamp: now,
	}
	if err := s.producer.Publish(ctx, s.topic, file.ID.String(), event); err != nil {
		// Log warning but do NOT return error: upload succeeded
		log.Printf("[FileService] WARNING: failed to publish file.uploaded event: %v", err)
	}
	return &UploadResult{File: file}, nil
}

// sanitizeFilename strips dangerous characters from filename
func sanitizeFilename(name string) string {
	base := strings.TrimSuffix(name, getExtension(name)) // Strip extension first
	replacer := strings.NewReplacer(" ", "_", "/", "_", "\\", "_", "..", "_")
	return replacer.Replace(base)
}

// getExtension returns file extension with dot: ".jpg", ".pdf"
func getExtension(filename string) string {
	for i := len(filename) - 1; i >= 0; i-- {
		if filename[i] == '.' {
			return filename[i:]
		}
	}
	return ""
}

func NewFileService(
	s storage.Storage,
	r repository.FileRepository,
	bucket string,
	producer queue.EventProducer,
	topic string,
) FileService {
	return &fileService{
		storage:  s,
		repo:     r,
		bucket:   bucket,
		producer: producer,
		topic:    topic,
	}
}
