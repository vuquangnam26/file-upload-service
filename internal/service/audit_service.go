package service

import (
	"context"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/repository"
	"log"
	"time"

	"github.com/google/uuid"
)

// AuditService records security-relevant user actions for compliance and forensics.
type AuditService interface {
	Record(ctx context.Context, entry domain.AuditLog)
	ListRecent(ctx context.Context, limit int) ([]domain.AuditLog, error)
}

type auditService struct {
	repo repository.AuditRepository
}

func NewAuditService(repo repository.AuditRepository) AuditService {
	return &auditService{repo: repo}
}

func (s *auditService) Record(ctx context.Context, entry domain.AuditLog) {
	if s == nil || s.repo == nil {
		return
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if err := s.repo.Create(ctx, &entry); err != nil {
		log.Printf("[Audit] Warning: failed to persist audit log (%s): %v", entry.Action, err)
	}
}

func (s *auditService) ListRecent(ctx context.Context, limit int) ([]domain.AuditLog, error) {
	return s.repo.ListRecent(ctx, limit)
}
