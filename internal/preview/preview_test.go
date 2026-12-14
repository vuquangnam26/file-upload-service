package preview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
)

type stubGenerator struct {
	tag string
}

func (s *stubGenerator) Generate(_ context.Context, _ io.Reader, _ string) (*Result, error) {
	return &Result{
		Reader:      strings.NewReader(s.tag),
		Size:        int64(len(s.tag)),
		ContentType: "image/jpeg",
	}, nil
}

func TestDispatcher_RoutesByMimeType(t *testing.T) {
	d := &dispatcher{
		image: &stubGenerator{tag: "image"},
		pdf:   &stubGenerator{tag: "pdf"},
		video: &stubGenerator{tag: "video"},
	}

	tests := []struct {
		mime    string
		wantTag string
		wantErr error
	}{
		{"image/jpeg", "image", nil},
		{"image/png", "image", nil},
		{"image/gif", "image", nil},
		{"image/jpeg; charset=binary", "image", nil},
		{"application/pdf", "pdf", nil},
		{"video/mp4", "video", nil},
		{"video/quicktime", "video", nil},
		{"image/webp", "", ErrUnsupported},
		{"text/plain", "", ErrUnsupported},
		{"application/octet-stream", "", ErrUnsupported},
	}

	for _, tc := range tests {
		t.Run(tc.mime, func(t *testing.T) {
			res, err := d.Generate(context.Background(), strings.NewReader("data"), tc.mime)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got, _ := io.ReadAll(res.Reader)
			if string(got) != tc.wantTag {
				t.Fatalf("expected tag %q, got %q", tc.wantTag, string(got))
			}
		})
	}
}

func TestImageGenerator_ProducesJPEG(t *testing.T) {
	// Build a small 200x100 PNG in memory.
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 180, B: 240, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}

	gen := newImageGenerator(100, 100)
	res, err := gen.Generate(context.Background(), &pngBuf, "image/png")
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if res.ContentType != "image/jpeg" {
		t.Fatalf("expected ContentType image/jpeg, got %s", res.ContentType)
	}
	if res.Size <= 0 {
		t.Fatalf("expected Size > 0, got %d", res.Size)
	}
	outBytes, err := io.ReadAll(res.Reader)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if len(outBytes) != int(res.Size) {
		t.Fatalf("expected %d bytes, read %d", res.Size, len(outBytes))
	}
}

func TestRunCommandInTempDir_MissingBinary(t *testing.T) {
	_, err := runCommandInTempDir(
		context.Background(),
		5*time.Second,
		"nonexistent-preview-binary-xyz",
		"input.bin",
		strings.NewReader("abc"),
		func(_, _ string) ([]string, func() ([]byte, error)) {
			return nil, func() ([]byte, error) { return nil, nil }
		},
	)
	if err == nil {
		t.Fatal("expected error for missing binary, got nil")
	}
	if !strings.Contains(err.Error(), "not found in PATH") {
		t.Fatalf("expected 'not found in PATH' error, got: %v", err)
	}
}
