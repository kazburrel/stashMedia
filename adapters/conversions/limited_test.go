package conversions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/adapters/conversions"
	"app/bootstrap"
	"app/media"
)

type converter struct {
	entered chan struct{}
	release chan struct{}
	calls   chan string
}

func (c *converter) Probe(context.Context, string) (media.Info, error) { return media.Info{}, nil }
func (c *converter) MP4(context.Context, string, string) error         { c.calls <- "remux"; return nil }
func (c *converter) GIF(ctx context.Context, source, output string, request media.Request, progress func(int) error) error {
	close(c.entered)
	select {
	case <-c.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (c *converter) Compress(context.Context, string, string, media.Request, media.Info, func(int) error) error {
	c.calls <- "compress"
	return nil
}

func TestHeavyConversionsAreSerializedAndWaitingCanBeCancelled(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"APP_ENV": "testing", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "RECAPTCHA_ENABLED": "false", "OTEL_SDK_DISABLED": "true"}))
	inner := &converter{entered: make(chan struct{}), release: make(chan struct{}), calls: make(chan string, 2)}
	limited := &conversions.Limited{Converter: inner}
	first := make(chan error, 1)
	go func() {
		first <- limited.GIF(client.Context(), "source", "output", media.Request{}, func(int) error { return nil })
	}()
	select {
	case <-inner.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first conversion did not start")
	}
	ctx, cancel := context.WithCancel(client.Context())
	cancel()
	if err := limited.Compress(ctx, "source", "output", media.Request{}, media.Info{}, func(int) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting cancellation lost: %v", err)
	}
	select {
	case <-inner.calls:
		t.Fatal("a second heavy conversion ran while the first held its slot")
	default:
	}
	close(inner.release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := limited.MP4(client.Context(), "source", "output"); err != nil {
		t.Fatal("conversion slot was not released", err)
	}
}

func TestCancellingAnActiveConversionReleasesItsLease(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"APP_ENV": "testing", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "RECAPTCHA_ENABLED": "false", "OTEL_SDK_DISABLED": "true"}))
	inner := &converter{entered: make(chan struct{}), release: make(chan struct{}), calls: make(chan string, 1)}
	limited := &conversions.Limited{Converter: inner}
	ctx, cancel := context.WithCancel(client.Context())
	done := make(chan error, 1)
	go func() { done <- limited.GIF(ctx, "source", "output", media.Request{}, func(int) error { return nil }) }()
	select {
	case <-inner.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("conversion did not start")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation was lost", err)
	}
	next, stop := context.WithTimeout(client.Context(), time.Second)
	defer stop()
	if err := limited.MP4(next, "source", "output"); err != nil {
		t.Fatal("cancelled work left a live conversion lease", err)
	}
}
