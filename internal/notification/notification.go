package notification

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Message represents a notification payload delivered to users via WebSocket or Email.
type Message struct {
	Type      string         `json:"type"`
	FileID    uuid.UUID      `json:"file_id"`
	FileName  string         `json:"file_name,omitempty"`
	Status    string         `json:"status,omitempty"`
	Summary   string         `json:"summary"`
	Data      map[string]any `json:"data,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
}

// Notifier delivers a notification message to a target recipient.
// Dependency Inversion: NotificationWorker depends on this interface rather than concrete transports.
type Notifier interface {
	Notify(ctx context.Context, recipient string, msg Message) error
}

// MultiNotifier fans out a single notification to multiple Notifier channels.
type MultiNotifier struct {
	notifiers []Notifier
}

// NewMultiNotifier creates a composite Notifier that delivers to all provided notifiers.
func NewMultiNotifier(notifiers ...Notifier) *MultiNotifier {
	return &MultiNotifier{notifiers: notifiers}
}

// Notify sends msg to all configured notifiers and joins any errors.
func (m *MultiNotifier) Notify(ctx context.Context, recipient string, msg Message) error {
	var errs []error
	for _, n := range m.notifiers {
		if n == nil {
			continue
		}
		if err := n.Notify(ctx, recipient, msg); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
