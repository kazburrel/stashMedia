package media_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"app/artifacts"
	"app/media"
)

type qualityConverter struct {
	source     media.Info
	output     media.Info
	compressed bool
	failure    error
}

func (c *qualityConverter) Probe(ctx context.Context, path string) (media.Info, error) {
	if filepath.Base(path) == "source.mp4" {
		return c.source, nil
	}
	return c.output, nil
}
func (c *qualityConverter) MP4(context.Context, string, string) error {
	return errors.New("unexpected remux")
}
func (c *qualityConverter) GIF(context.Context, string, string, media.Request, func(int) error) error {
	return errors.New("unexpected GIF")
}
func (c *qualityConverter) Compress(ctx context.Context, source, output string, request media.Request, info media.Info, progress func(int) error) error {
	c.compressed = true
	if c.failure != nil {
		return c.failure
	}
	if err := os.WriteFile(output, []byte("small mp4"), 0600); err != nil {
		return err
	}
	return progress(99)
}

func TestQualityPipelineOnlyEncodesWhenRequired(t *testing.T) {
	for _, test := range []struct {
		name, quality string
		width, height int
		encode        bool
	}{{"original", "original", 1280, 720, false}, {"native small", "360", 640, 360, false}, {"compressed", "360", 1280, 720, true}} {
		t.Run(test.name, func(t *testing.T) {
			workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
			if err != nil {
				t.Fatal(err)
			}
			extractor := &fakeExtractor{}
			converter := &qualityConverter{source: media.Info{DurationMS: 8000, Container: "mp4", VideoCodec: "h264", Width: test.width, Height: test.height}, output: media.Info{DurationMS: 8000, Container: "mp4", VideoCodec: "h264", Width: 640, Height: 360}}
			pipeline := &media.Processor{Extractor: extractor, Converter: converter}
			result, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{Metadata: `{"id":"1","formats":[{}]}`, SourceID: "1", Position: 1, Format: "mp4", Quality: test.quality}, func(string, int) error { return nil })
			if err != nil || converter.compressed != test.encode {
				t.Fatalf("encoded=%v, err=%v", converter.compressed, err)
			}
			if extractor.inspections != 0 {
				t.Fatal("quality choice re-extracted the post")
			}
			if result.Width > test.width || result.Height > test.height {
				t.Fatal("output was upscaled")
			}
		})
	}
}

func TestCompressionPropagatesCancellationAndRejectsBadOutput(t *testing.T) {
	for _, name := range []string{"cancelled", "upscaled", "bad codec"} {
		t.Run(name, func(t *testing.T) {
			workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
			if err != nil {
				t.Fatal(err)
			}
			converter := &qualityConverter{source: media.Info{DurationMS: 8000, Container: "mp4", VideoCodec: "h264", Width: 1280, Height: 720}, output: media.Info{DurationMS: 8000, Container: "mp4", VideoCodec: "h264", Width: 1920, Height: 1080}}
			if name == "cancelled" {
				converter.failure = context.Canceled
			}
			if name == "bad codec" {
				converter.output.VideoCodec = "vp9"
			}
			pipeline := &media.Processor{Extractor: &fakeExtractor{}, Converter: converter}
			_, err = pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{Metadata: "saved", SourceID: "1", Position: 1, Format: "mp4", Quality: "360"}, func(string, int) error { return nil })
			if err == nil {
				t.Fatal("invalid conversion succeeded")
			}
			if name == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation was lost")
			}
		})
	}
}
