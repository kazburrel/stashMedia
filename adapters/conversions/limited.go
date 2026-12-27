package conversions

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/cache"

	"app/media"
)

type Limited struct{ Converter media.Converter }

func (c *Limited) Probe(ctx context.Context, path string) (media.Info, error) {
	return c.Converter.Probe(ctx, path)
}
func (c *Limited) MP4(ctx context.Context, source, output string) error {
	return c.run(ctx, func() error { return c.Converter.MP4(ctx, source, output) })
}
func (c *Limited) GIF(ctx context.Context, source, output string, request media.Request, progress func(int) error) error {
	return c.run(ctx, func() error { return c.Converter.GIF(ctx, source, output, request, progress) })
}
func (c *Limited) Compress(ctx context.Context, source, output string, request media.Request, info media.Info, progress func(int) error) error {
	return c.run(ctx, func() error { return c.Converter.Compress(ctx, source, output, request, info, progress) })
}
func (c *Limited) run(ctx context.Context, run func() error) (err error) {
	lock := cache.Lock("media:conversion", 5*time.Minute)
	if err := lock.Block(ctx, 4*time.Minute); err != nil {
		return err
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		_, releaseErr := lock.Release(cleanup)
		err = errors.Join(err, releaseErr)
	}()
	return run()
}
