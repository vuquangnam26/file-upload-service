package preview

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type videoGenerator struct {
	bin      string
	maxWidth int
	timeout  time.Duration
}

func newVideoGenerator(bin string, maxWidth int, timeout time.Duration) Generator {
	return &videoGenerator{
		bin:      bin,
		maxWidth: maxWidth,
		timeout:  timeout,
	}
}

func (g *videoGenerator) Generate(ctx context.Context, r io.Reader, mimeType string) (*Result, error) {
	data, err := runCommandInTempDir(
		ctx,
		g.timeout,
		g.bin,
		"input.video",
		r,
		func(tmpDir, inPath string) ([]string, func() ([]byte, error)) {
			outPath := filepath.Join(tmpDir, "frame.jpg")
			scaleFilter := fmt.Sprintf("scale=%d:-1", g.maxWidth)
			args := []string{
				"-y",
				"-ss", "00:00:01",
				"-i", inPath,
				"-frames:v", "1",
				"-vf", scaleFilter,
				"-q:v", "4",
				outPath,
			}
			readOutput := func() ([]byte, error) {
				return os.ReadFile(outPath)
			}
			return args, readOutput
		},
	)
	if err != nil {
		return nil, err
	}

	return &Result{
		Reader:      bytes.NewReader(data),
		Size:        int64(len(data)),
		ContentType: "image/jpeg",
	}, nil
}
