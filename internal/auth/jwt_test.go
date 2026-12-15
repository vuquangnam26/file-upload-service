package auth

import (
	"errors"
	"file-upload-service/internal/domain"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTManager_AccessAndRefresh(t *testing.T) {
	mgr := NewJWTManager("access-secret", "refresh-secret", time.Hour, 24*time.Hour)
	user := &domain.User{
		ID:    uuid.New(),
		Email: "alice@example.com",
		Role:  domain.RoleUser,
	}

	access, err := mgr.GenerateAccessToken(user)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	refresh, err := mgr.GenerateRefreshToken(user)
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	claims, err := mgr.VerifyAccessToken(access)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.UserID != user.ID || claims.Email != user.Email || claims.Role != domain.RoleUser {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Refresh token must not verify as an access token (separate secret).
	if _, err := mgr.VerifyAccessToken(refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken when passing refresh token to VerifyAccessToken, got %v", err)
	}

	rClaims, err := mgr.VerifyRefreshToken(refresh)
	if err != nil || rClaims.UserID != user.ID {
		t.Fatalf("VerifyRefreshToken failed: claims=%+v err=%v", rClaims, err)
	}
}
