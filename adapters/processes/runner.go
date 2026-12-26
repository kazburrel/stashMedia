package processes

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"go.laravel.com/process"
)

type LaravelRunner struct{}

func (LaravelRunner) Run(ctx context.Context, output io.Writer, executable string, args ...string) error {
	started := time.Now()
	stage := filepath.Base(executable)
	if slices.Contains(args, "--dump-single-json") {
		stage = "extraction"
	}
	if slices.Contains(args, "--load-info-json") {
		stage = "cached_download"
	}
	defer func() {
		slog.InfoContext(ctx, "media stage finished", "stage", stage, "elapsed_ms", time.Since(started).Milliseconds())
	}()
	tail := &tailWriter{}
	_, err := process.Timeout(2*time.Minute).Stdout(output).Stderr(tail).Quietly().EnsureSuccessful().Run(ctx, executable, args...)
	if err != nil {
		return fmt.Errorf("%s: %w (%s)", filepath.Base(executable), err, tail.text)
	}
	return nil
}

type tailWriter struct{ text string }

func (w *tailWriter) Write(p []byte) (int, error) {
	text := w.text + string(p)
	if len(text) > 4096 {
		text = text[len(text)-4096:]
	}
	w.text = text
	return len(p), nil
}
