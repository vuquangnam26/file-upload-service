package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// ocrServerExtractor calls the otiai10/ocrserver REST API.
// API: POST /file  (multipart/form-data, field "file")
// Response: {"result": "<extracted text>"}
type ocrServerExtractor struct {
	endpoint string        // e.g. "http://localhost:8082"
	timeout  time.Duration
}

// NewOCRServerExtractor creates an Extractor backed by the otiai10/ocrserver container.
func NewOCRServerExtractor(endpoint string, timeout time.Duration) Extractor {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &ocrServerExtractor{
		endpoint: strings.TrimRight(endpoint, "/"),
		timeout:  timeout,
	}
}

// ocrResponse mirrors the JSON returned by otiai10/ocrserver: {"result": "..."}
type ocrResponse struct {
	Result string `json:"result"`
}

func (e *ocrServerExtractor) Extract(ctx context.Context, r io.Reader, mimeType string) (*ExtractResult, error) {
	// 1. Buffer image bytes (ocrserver needs content-length in multipart)
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("ocr.Extract: failed to read image bytes: %w", err)
	}

	// 2. Build multipart body
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "image")
	if err != nil {
		return nil, fmt.Errorf("ocr.Extract: failed to create form file: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return nil, fmt.Errorf("ocr.Extract: failed to write image to form: %w", err)
	}
	writer.Close()

	// 3. POST to ocrserver
	reqCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, e.endpoint+"/file", &body)
	if err != nil {
		return nil, fmt.Errorf("ocr.Extract: failed to build request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ocr.Extract: HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ocr.Extract: ocrserver returned status %d", resp.StatusCode)
	}

	// 4. Decode {"result": "..."}
	var ocrResp ocrResponse
	if err := json.NewDecoder(resp.Body).Decode(&ocrResp); err != nil {
		return nil, fmt.Errorf("ocr.Extract: failed to decode response: %w", err)
	}

	return &ExtractResult{Text: strings.TrimSpace(ocrResp.Result)}, nil
}
