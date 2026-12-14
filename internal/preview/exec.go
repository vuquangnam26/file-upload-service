package preview

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// runCommandInTempDir writes r to an input file inside an isolated temp directory,
// invokes bin with args returned by buildArgs(tmpDir, inPath), and cleans up tmpDir on return.
func runCommandInTempDir(
	ctx context.Context,
	timeout time.Duration,
	bin string,
	inputName string,
	r io.Reader,
	buildArgs func(tmpDir, inPath string) (args []string, readOutput func() ([]byte, error)),
) ([]byte, error) {
	resolvedBin, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("preview.exec: binary %q not found in PATH: %w", bin, err)
	}

	tmpDir, err := os.MkdirTemp("", "preview-*")
	if err != nil {
		return nil, fmt.Errorf("preview.exec: create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, inputName)
	inFile, err := os.Create(inPath)
	if err != nil {
		return nil, fmt.Errorf("preview.exec: create temp input file: %w", err)
	}
	if _, err := io.Copy(inFile, r); err != nil {
		inFile.Close()
		return nil, fmt.Errorf("preview.exec: write input stream: %w", err)
	}
	if err := inFile.Close(); err != nil {
		return nil, fmt.Errorf("preview.exec: close input file: %w", err)
	}

	args, readOutput := buildArgs(tmpDir, inPath)

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(execCtx, resolvedBin, args...)
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("preview.exec: %s failed (%w): %s", bin, err, stderr.String())
	}

	out, err := readOutput()
	if err != nil {
		return nil, fmt.Errorf("preview.exec: read output: %w", err)
	}
	return out, nil
}
