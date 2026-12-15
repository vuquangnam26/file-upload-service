package service

import (
	"context"
	"database/sql"
	"errors"
	"file-upload-service/internal/auth"
	"file-upload-service/internal/domain"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memUserRepo struct {
	byEmail map[string]*domain.User
	byID    map[uuid.UUID]*domain.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{
		byEmail: make(map[string]*domain.User),
		byID:    make(map[uuid.UUID]*domain.User),
	}
}

func (m *memUserRepo) Create(_ context.Context, u *domain.User) error {
	m.byEmail[u.Email] = u
	m.byID[u.ID] = u
	return nil
}

func (m *memUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	u, ok := m.byEmail[email]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return u, nil
}

func (m *memUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, ok := m.byID[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return u, nil
}

type fakeSecStorage struct {
	deletedKeys []string
}

func (f *fakeSecStorage) Upload(context.Context, string, io.Reader, int64, string) error { return nil }
func (f *fakeSecStorage) Download(context.Context, string) (io.ReadCloser, error)        { return nil, nil }
func (f *fakeSecStorage) GetPresignedUploadURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (f *fakeSecStorage) GetPresignedDownloadURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (f *fakeSecStorage) Delete(_ context.Context, key string) error {
	f.deletedKeys = append(f.deletedKeys, key)
	return nil
}

type fakeSecFileRepo struct {
	files       map[uuid.UUID]*domain.File
	softDeleted []uuid.UUID
}

func (f *fakeSecFileRepo) Create(_ context.Context, file *domain.File) error {
	f.files[file.ID] = file
	return nil
}
func (f *fakeSecFileRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.File, error) {
	file, ok := f.files[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return file, nil
}
func (f *fakeSecFileRepo) UpdateStatus(context.Context, uuid.UUID, domain.FileStatus) error { return nil }
func (f *fakeSecFileRepo) SoftDelete(_ context.Context, id uuid.UUID) error {
	f.softDeleted = append(f.softDeleted, id)
	return nil
}
func (f *fakeSecFileRepo) UpdateThumbnailKey(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeSecFileRepo) UpdateOCRText(context.Context, uuid.UUID, string) error      { return nil }
func (f *fakeSecFileRepo) UpdatePreviewKey(context.Context, uuid.UUID, string) error   { return nil }

func TestAuthService_RegisterLoginRefresh(t *testing.T) {
	repo := newMemUserRepo()
	mgr := auth.NewJWTManager("a-sec", "r-sec", time.Hour, 24*time.Hour)
	svc := NewAuthService(repo, mgr)

	tokens, err := svc.Register(context.Background(), "Alice@example.com", "secret123", domain.RoleUser)
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("expected non-empty tokens")
	}

	// Duplicate email fails.
	if _, err := svc.Register(context.Background(), "alice@example.com", "secret123", domain.RoleUser); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}

	// Wrong password fails.
	if _, err := svc.Login(context.Background(), "alice@example.com", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// Valid login + refresh succeed.
	logged, err := svc.Login(context.Background(), "alice@example.com", "secret123")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	refreshed, err := svc.Refresh(context.Background(), logged.RefreshToken)
	if err != nil || refreshed.AccessToken == "" {
		t.Fatalf("Refresh failed: %v", err)
	}
}

func TestFileService_RBACAndDelete(t *testing.T) {
	fileID := uuid.New()
	repo := &fakeSecFileRepo{
		files: map[uuid.UUID]*domain.File{
			fileID: {
				ID:           fileID,
				ObjectKey:    "uploads/test.jpg",
				ThumbnailKey: "thumbnails/test.jpg",
				PreviewKey:   "previews/test/page-1.jpg",
				UploadedBy:   "owner@example.com",
			},
		},
	}
	st := &fakeSecStorage{}
	svc := NewFileService(st, repo, "file-uploads", nil, "file.uploaded")

	// Other normal user cannot read or delete.
	if _, err := svc.GetByIDAuthorized(context.Background(), fileID, "stranger@example.com", domain.RoleUser); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on GetByIDAuthorized, got %v", err)
	}
	if err := svc.Delete(context.Background(), fileID, "stranger@example.com", domain.RoleUser); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on Delete, got %v", err)
	}

	// Owner can read & delete; removes object + thumbnail + preview and soft-deletes DB row.
	if _, err := svc.GetByIDAuthorized(context.Background(), fileID, "owner@example.com", domain.RoleUser); err != nil {
		t.Fatalf("owner GetByIDAuthorized failed: %v", err)
	}
	if err := svc.Delete(context.Background(), fileID, "owner@example.com", domain.RoleUser); err != nil {
		t.Fatalf("owner Delete failed: %v", err)
	}
	if len(st.deletedKeys) != 3 {
		t.Fatalf("expected 3 deleted storage keys, got %v", st.deletedKeys)
	}
	if len(repo.softDeleted) != 1 || repo.softDeleted[0] != fileID {
		t.Fatalf("expected file soft-deleted, got %v", repo.softDeleted)
	}
}
