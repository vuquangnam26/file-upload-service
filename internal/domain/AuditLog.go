package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type AuditLog struct {
	bun.BaseModel `bun:"table:audit_logs,alias:al"`

	ID           uuid.UUID `bun:"id,pk,type:uuid"    json:"id"`
	UserID       string    `bun:"user_id"            json:"user_id,omitempty"`
	Action       string    `bun:"action,notnull"     json:"action"`
	ResourceType string    `bun:"resource_type"      json:"resource_type,omitempty"`
	ResourceID   string    `bun:"resource_id"        json:"resource_id,omitempty"`
	IP           string    `bun:"ip"                 json:"ip,omitempty"`
	UserAgent    string    `bun:"user_agent"         json:"user_agent,omitempty"`
	Status       string    `bun:"status,notnull"     json:"status"`
	Detail       string    `bun:"detail"             json:"detail,omitempty"`
	CreatedAt    time.Time `bun:"created_at,notnull" json:"created_at"`
}
