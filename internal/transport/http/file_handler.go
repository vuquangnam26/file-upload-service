package http

import (
	"encoding/json"
	"errors"
	"file-upload-service/internal/domain"
	"file-upload-service/internal/service"
	"file-upload-service/internal/transport/http/middleware"
	"net/http"

	"github.com/google/uuid"
)

type FileHandler struct {
	fileService service.FileService
	audit       service.AuditService
}

func NewFileHandler(fs service.FileService, audit service.AuditService) *FileHandler {
	return &FileHandler{
		fileService: fs,
		audit:       audit,
	}
}

// RegisterRouters registers protected file routes.
func (h *FileHandler) RegisterRouters(mux *http.ServeMux, authWrap func(http.Handler) http.Handler) {
	mux.Handle("POST /api/v1/files/upload", authWrap(http.HandlerFunc(h.Upload)))
	mux.Handle("GET /api/v1/files/{id}", authWrap(http.HandlerFunc(h.GetByID)))
	mux.Handle("DELETE /api/v1/files/{id}", authWrap(http.HandlerFunc(h.Delete)))
}

// Upload handles POST /api/v1/files/upload
func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// 1. Limit body size before parsing (HTTP layer guard)
	r.Body = http.MaxBytesReader(w, r.Body, 100*1024*1024) // 100MB
	// 2. Parse multipart form (32MB in memory, rest to disk)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		respondError(w, http.StatusBadRequest, "failed to parse form: "+err.Error())
		return
	}
	// 3. Extract file from multipart form
	file, header, err := r.FormFile("file")
	if err != nil {
		respondError(w, http.StatusBadRequest, "field 'file' is required")
		return
	}
	defer file.Close()

	// 4. Delegate to FileService using authenticated user email
	result, err := h.fileService.Upload(r.Context(), service.UploadInput{
		Reader:     file,
		Filename:   header.Filename,
		Size:       header.Size,
		UploadedBy: claims.Email,
	})
	if err != nil {
		h.recordAudit(r, claims.Email, "upload", "file", "", "failed", err.Error())
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	h.recordAudit(r, claims.Email, "upload", "file", result.File.ID.String(), "success", result.File.OriginalName)
	respondJSON(w, http.StatusCreated, result.File)
}

// GetByID handles GET /api/v1/files/{id}
func (h *FileHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	idStr := r.PathValue("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid file id")
		return
	}

	file, err := h.fileService.GetByIDAuthorized(r.Context(), id, claims.Email, claims.Role)
	if err != nil {
		if errors.Is(err, service.ErrForbidden) {
			h.recordAudit(r, claims.Email, "read", "file", id.String(), "denied", "RBAC forbidden")
			respondError(w, http.StatusForbidden, "access denied")
			return
		}
		respondError(w, http.StatusNotFound, "file not found")
		return
	}

	h.recordAudit(r, claims.Email, "read", "file", id.String(), "success", "")
	respondJSON(w, http.StatusOK, file)
}

// Delete handles DELETE /api/v1/files/{id}
func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	idStr := r.PathValue("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid file id")
		return
	}

	err = h.fileService.Delete(r.Context(), id, claims.Email, claims.Role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			h.recordAudit(r, claims.Email, "delete", "file", id.String(), "denied", "RBAC forbidden")
			respondError(w, http.StatusForbidden, "access denied")
		case errors.Is(err, service.ErrFileNotFound):
			respondError(w, http.StatusNotFound, "file not found")
		default:
			h.recordAudit(r, claims.Email, "delete", "file", id.String(), "failed", err.Error())
			respondError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	h.recordAudit(r, claims.Email, "delete", "file", id.String(), "success", "")
	respondJSON(w, http.StatusOK, map[string]string{
		"message": "file deleted",
		"id":      id.String(),
	})
}

func (h *FileHandler) recordAudit(r *http.Request, userID, action, resType, resID, status, detail string) {
	if h.audit == nil {
		return
	}
	h.audit.Record(r.Context(), domain.AuditLog{
		UserID:       userID,
		Action:       action,
		ResourceType: resType,
		ResourceID:   resID,
		IP:           middleware.ClientIP(r),
		UserAgent:    r.UserAgent(),
		Status:       status,
		Detail:       detail,
	})
}

// --- helpers ---
type errorResponse struct {
	Error string `json:"error"`
}

func respondJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, code int, msg string) {
	respondJSON(w, code, errorResponse{Error: msg})
}
