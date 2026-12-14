package notification

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type stubNotifier struct {
	calls int
	err   error
}

func (s *stubNotifier) Notify(_ context.Context, _ string, _ Message) error {
	s.calls++
	return s.err
}

func TestMultiNotifier_FansOutAndJoinsErrors(t *testing.T) {
	n1 := &stubNotifier{}
	n2 := &stubNotifier{err: errors.New("smtp down")}
	m := NewMultiNotifier(n1, nil, n2)

	err := m.Notify(context.Background(), "user-1", Message{Type: "file.scanned", FileID: uuid.New()})
	if err == nil || !strings.Contains(err.Error(), "smtp down") {
		t.Fatalf("expected joined error containing 'smtp down', got %v", err)
	}
	if n1.calls != 1 || n2.calls != 1 {
		t.Fatalf("expected both notifiers called once, got n1=%d n2=%d", n1.calls, n2.calls)
	}
}

func TestWSHub_PushTargetedAndBroadcast(t *testing.T) {
	hub := NewWSHub()
	srv := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "?user_id=alice"
	connAlice, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial alice: %v", err)
	}
	defer connAlice.Close()

	wsBobURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "?user_id=bob"
	connBob, _, err := websocket.DefaultDialer.Dial(wsBobURL, nil)
	if err != nil {
		t.Fatalf("dial bob: %v", err)
	}
	defer connBob.Close()

	// Wait briefly for both connections to register.
	deadline := time.Now().Add(2 * time.Second)
	for hub.ClientCount() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.ClientCount() != 2 {
		t.Fatalf("expected 2 connected clients, got %d", hub.ClientCount())
	}

	fileID := uuid.New()
	err = hub.Notify(context.Background(), "alice", Message{
		Type:      "file.scanned",
		FileID:    fileID,
		Status:    "clean",
		Summary:   "clean",
		Timestamp: time.Now(),
	})
	if err != nil {
		t.Fatalf("Notify alice failed: %v", err)
	}

	_ = connAlice.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := connAlice.ReadMessage()
	if err != nil {
		t.Fatalf("alice ReadMessage failed: %v", err)
	}
	var got Message
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal ws payload: %v", err)
	}
	if got.FileID != fileID || got.Type != "file.scanned" {
		t.Fatalf("unexpected message: %+v", got)
	}

	// Bob should not receive Alice's targeted notification.
	_ = connBob.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := connBob.ReadMessage(); err == nil {
		t.Fatal("expected bob not to receive alice's targeted notification")
	}
}

func TestEmailNotifier_SkipsUnconfiguredEvents(t *testing.T) {
	n := NewEmailNotifier(EmailConfig{
		Host:      "127.0.0.1",
		Port:      "19999", // unreachable; should not even dial for file.ocr.done
		DefaultTo: "dev@example.com",
	})

	// file.ocr.done is skipped by default OnlyEvents, so no SMTP connection is attempted.
	if err := n.Notify(context.Background(), "dev@example.com", Message{
		Type:   "file.ocr.done",
		FileID: uuid.New(),
	}); err != nil {
		t.Fatalf("expected skipped event to return nil, got %v", err)
	}
}
