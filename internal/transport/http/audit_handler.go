package http

import (
	"file-upload-service/internal/domain"
	"file-upload-service/internal/service"
	"file-upload-service/internal/transport/http/middleware"
	"net/http"
	"strconv"
)

type AuditHandler struct {
	audit service.AuditService
}

func NewAuditHandler(audit service.AuditService) *AuditHandler {
	return &AuditHandler{audit: audit}
}

func (h *AuditHandler) RegisterRoutes(
	mux *http.ServeMux,
	authWrap func(http.Handler) http.Handler,
) {
	adminOnly := middleware.RequireRole(domain.RoleAdmin)
	mux.Handle("GET /api/v1/audit-logs", authWrap(adminOnly(http.HandlerFunc(h.ListRecent))))
}

func (h *AuditHandler) ListRecent(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	logs, err := h.audit.ListRecent(r.Context(), limit)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to load audit logs")
		return
	}
	respondJSON(w, http.StatusOK, logs)
}
