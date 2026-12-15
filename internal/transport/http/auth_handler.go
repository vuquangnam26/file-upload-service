package http

import (
	"encoding/json"
	"errors"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/service"
	"file-upload-service/internal/transport/http/middleware"
	"net/http"
)

type AuthHandler struct {
	authService service.AuthService
	audit       service.AuditService
}

func NewAuthHandler(as service.AuthService, audit service.AuditService) *AuthHandler {
	return &AuthHandler{
		authService: as,
		audit:       audit,
	}
}

func (h *AuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", h.Register)
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.Refresh)
}

type registerRequest struct {
	Email    string      `json:"email"`
	Password string      `json:"password"`
	Role     domain.Role `json:"role,omitempty"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	tokens, err := h.authService.Register(r.Context(), req.Email, req.Password, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrEmailExists):
			respondError(w, http.StatusConflict, err.Error())
		case errors.Is(err, service.ErrInvalidInput):
			respondError(w, http.StatusBadRequest, err.Error())
		default:
			respondError(w, http.StatusInternalServerError, "registration failed")
		}
		return
	}

	h.recordAudit(r, tokens.User.Email, "register", tokens.User.ID.String(), "success", string(tokens.User.Role))
	respondJSON(w, http.StatusCreated, tokens)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	tokens, err := h.authService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		h.recordAudit(r, req.Email, "login", "", "failed", "invalid credentials")
		respondError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	h.recordAudit(r, tokens.User.Email, "login", tokens.User.ID.String(), "success", "")
	respondJSON(w, http.StatusOK, tokens)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		respondError(w, http.StatusBadRequest, "refresh_token is required")
		return
	}

	tokens, err := h.authService.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		respondError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}

	h.recordAudit(r, tokens.User.Email, "refresh_token", tokens.User.ID.String(), "success", "")
	respondJSON(w, http.StatusOK, tokens)
}

func (h *AuthHandler) recordAudit(r *http.Request, userID, action, resID, status, detail string) {
	if h.audit == nil {
		return
	}
	h.audit.Record(r.Context(), domain.AuditLog{
		UserID:       userID,
		Action:       action,
		ResourceType: "user",
		ResourceID:   resID,
		IP:           middleware.ClientIP(r),
		UserAgent:    r.UserAgent(),
		Status:       status,
		Detail:       detail,
	})
}
