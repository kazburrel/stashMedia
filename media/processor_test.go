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

type fakeExtractor struct {
	entries     []media.Entry
	downloaded  bool
	inspections int
	err         error
}

func (f *fakeExtractor) Inspect(ctx context.Context, url string) ([]media.Entry, error) {
	f.inspections++
	return f.entries, f.err
}
func (f *fakeExtractor) Download(ctx context.Context, url string, request media.Request, path string, progress func(int) error) error {
	f.downloaded = true
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte("test mp4"), 0600); err != nil {
		return err
	}
	return progress(100)
}

type fakeConverter struct {
	sourceMS   int64
	request    *media.Request
	err        error
	sourceInfo *media.Info
	remuxed    bool
}

func (f *fakeConverter) Probe(ctx context.Context, path string) (media.Info, error) {
	if filepath.Base(path) == "result.mp4" {
		return media.Info{DurationMS: f.sourceMS, Container: "mp4", VideoCodec: "h264"}, nil
	}
	if filepath.Base(path) == "source.mp4" {
		if f.sourceInfo != nil {
			return *f.sourceInfo, nil
		}
		return media.Info{DurationMS: f.sourceMS, Container: "mov,mp4,m4a,3gp,3g2,mj2", Brand: "isom", VideoCodec: "h264"}, nil
	}
	return media.Info{DurationMS: f.request.EndMS - f.request.StartMS, Container: "gif", VideoCodec: "gif"}, nil
}
func (f *fakeConverter) Compress(context.Context, string, string, media.Request, media.Info, func(int) error) error {
	return errors.New("unexpected compression")
}
func (f *fakeConverter) MP4(ctx context.Context, source, output string) error {
	f.remuxed = true
	return os.WriteFile(output, []byte("test mp4"), 0600)
}
func (f *fakeConverter) GIF(ctx context.Context, source, output string, request media.Request, progress func(int) error) error {
	f.request = &request
	if f.err != nil {
		return f.err
	}
	if err := os.WriteFile(output, []byte("GIF89a"), 0600); err != nil {
		return err
	}
	return progress(99)
}

func TestPipelineCanSaveMP4WithoutAConversionOrFramework(t *testing.T) {
	files := &artifacts.Local{Root: t.TempDir()}
	key := artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"}
	workspace, err := files.Prepare(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	extractor := &fakeExtractor{entries: []media.Entry{{SourceID: "1", DurationMS: 60000}}}
	converter := &fakeConverter{sourceMS: 60000}
	pipeline := &media.Processor{Extractor: extractor, Converter: converter}
	result, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{SourceID: "1", Position: 1, Format: "mp4"}, func(string, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if result.Bytes != 8 || !extractor.downloaded || converter.request != nil {
		t.Fatalf("unexpected result: %+v", result)
	}
	file, err := files.Open(t.Context(), key, "result.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Content.Close()
	if _, err := files.Open(t.Context(), key, "source.mp4"); !os.IsNotExist(err) {
		t.Fatal("source was not promoted to final output")
	}
}

func TestPipelineTrimsGIFAndDeletesTheTemporarySource(t *testing.T) {
	files := &artifacts.Local{Root: t.TempDir()}
	key := artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"}
	workspace, err := files.Prepare(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	converter := &fakeConverter{sourceMS: 90000}
	pipeline := &media.Processor{Extractor: &fakeExtractor{entries: []media.Entry{{SourceID: "1", DurationMS: 90000}}}, Converter: converter}
	result, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{SourceID: "1", Position: 1, Format: "gif", StartMS: 45000, EndMS: 50000}, func(string, int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if result.Bytes != 6 || converter.request.StartMS != 45000 || converter.request.EndMS != 50000 {
		t.Fatalf("wrong trim: %+v", converter.request)
	}
	if _, err := os.Stat(workspace.Path("source.mp4")); !os.IsNotExist(err) {
		t.Fatal("temporary source remains")
	}
}

func TestUnknownGIFDurationIsCappedAtTheObservedSourceEnd(t *testing.T) {
	files := &artifacts.Local{Root: t.TempDir()}
	workspace, err := files.Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
	if err != nil {
		t.Fatal(err)
	}
	converter := &fakeConverter{sourceMS: 1800}
	pipeline := &media.Processor{Extractor: &fakeExtractor{entries: []media.Entry{{SourceID: "1"}}}, Converter: converter}
	result, err := pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{SourceID: "1", Position: 1, Format: "gif", EndMS: 30000}, func(string, int) error { return nil })
	if err != nil || result.EndMS != 1800 {
		t.Fatalf("unknown duration was not handled: %+v, %v", result, err)
	}
}

func TestChangedMediaIsRejectedBeforeDownloading(t *testing.T) {
	extractor := &fakeExtractor{entries: []media.Entry{{SourceID: "new"}}}
	pipeline := &media.Processor{Extractor: extractor, Converter: &fakeConverter{}}
	workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{SourceID: "old", Position: 1, Format: "mp4"}, func(string, int) error { return nil })
	if err == nil || extractor.downloaded {
		t.Fatal("downloaded an item whose identity changed")
	}
}

func TestPipelinePropagatesCancellationAndConverterErrors(t *testing.T) {
	sentinel := errors.New("converter failure")
	for _, failure := range []error{context.Canceled, sentinel} {
		workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
		if err != nil {
			t.Fatal(err)
		}
		pipeline := &media.Processor{Extractor: &fakeExtractor{entries: []media.Entry{{SourceID: "1", DurationMS: 60000}}}, Converter: &fakeConverter{sourceMS: 60000, err: failure}}
		_, err = pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{SourceID: "1", Position: 1, Format: "gif", EndMS: 5000}, func(string, int) error { return nil })
		if !errors.Is(err, failure) {
			t.Fatalf("lost failure: %v", err)
		}
	}
}

func TestSelectedItemsReuseInspectionWithoutReextracting(t *testing.T) {
	extractor := &fakeExtractor{err: errors.New("unnecessary inspection")}
	for i := 0; i < 2; i++ {
		workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
		if err != nil {
			t.Fatal(err)
		}
		converter := &fakeConverter{sourceMS: 8000}
		pipeline := &media.Processor{Extractor: extractor, Converter: converter}
		_, err = pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{Metadata: `{"id":"1","formats":[{}]}`, DurationMS: 8000, SourceID: "1", Position: 1, Format: "mp4"}, func(string, int) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if converter.remuxed {
			t.Fatal("compatible MP4 unnecessarily remuxed")
		}
	}
	if extractor.inspections != 0 {
		t.Fatal("selected items re-extracted existing metadata")
	}
}

func TestMP4RemuxesOnlyWhenContainerRequiresIt(t *testing.T) {
	for _, test := range []struct {
		name, container, codec string
		wantRemux, wantError   bool
	}{
		{"compatible", "mp4", "h264", false, false},
		{"wrong container", "mpegts", "h264", true, false},
		{"unsupported codec", "mp4", "vp9", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			workspace, err := (&artifacts.Local{Root: t.TempDir()}).Prepare(t.Context(), artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"})
			if err != nil {
				t.Fatal(err)
			}
			converter := &fakeConverter{sourceMS: 8000, sourceInfo: &media.Info{DurationMS: 8000, Container: test.container, VideoCodec: test.codec}}
			pipeline := &media.Processor{Extractor: &fakeExtractor{}, Converter: converter}
			_, err = pipeline.Process(t.Context(), "https://x.com/i/status/123", workspace, media.Request{Metadata: "saved", SourceID: "1", Position: 1, Format: "mp4"}, func(string, int) error { return nil })
			if (err != nil) != test.wantError || converter.remuxed != test.wantRemux {
				t.Fatalf("remux=%v, err=%v", converter.remuxed, err)
			}
		})
	}
}
