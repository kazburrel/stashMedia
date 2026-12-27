package media

import (
	"context"
	"errors"
	"io"
)

const MaxItems = 8
const MaxDuration = 30
const MaxSourceMS int64 = 10 * 60 * 1000
const MaxInputBytes int64 = 100 << 20
const MaxGIFBytes int64 = 50 << 20
const WorkingBytes int64 = 170 << 20

type Inspector interface {
	Inspect(context.Context, string) ([]Entry, error)
}
type Extractor interface {
	Inspector
	Download(context.Context, string, Request, string, func(int) error) error
}
type Converter interface {
	Probe(context.Context, string) (Info, error)
	MP4(context.Context, string, string) error
	GIF(context.Context, string, string, Request, func(int) error) error
	Compress(context.Context, string, string, Request, Info, func(int) error) error
}
type Workspace interface {
	Path(string) string
	Size(string, int64) (int64, error)
	Rename(string, string) error
	Remove(string) error
}
type Pipeline interface {
	Inspector
	Process(context.Context, string, Workspace, Request, func(string, int) error) (Result, error)
}
type Runner interface {
	Run(context.Context, io.Writer, string, ...string) error
}
type Processor struct {
	Extractor Extractor
	Converter Converter
}

func (p *Processor) Inspect(ctx context.Context, url string) ([]Entry, error) {
	return p.Extractor.Inspect(ctx, url)
}

type Result struct {
	Bytes      int64
	DurationMS int64
	EndMS      int64
	Width      int
	Height     int
}
type Failure struct {
	Message string
	Cause   error
}

func (e *Failure) Error() string {
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Message
}
func (e *Failure) Unwrap() error { return e.Cause }

type Request struct {
	Quality    string
	GIFPreset  string
	Metadata   string
	DurationMS int64
	SourceID   string
	Position   int
	Format     string
	StartMS    int64
	EndMS      int64
}

func (r Request) Validate(durationMS int64) error {
	if _, err := qualityHeight(r.Quality); err != nil {
		return err
	}
	if _, err := GIFPreset(r.GIFPreset); err != nil {
		return err
	}
	if r.Format != "mp4" && r.Format != "gif" {
		return errors.New("Choose MP4 or GIF.")
	}
	if durationMS > MaxSourceMS {
		return errors.New("Sources must be ten minutes or shorter.")
	}
	if r.Format == "mp4" {
		if r.StartMS != 0 || r.EndMS != 0 {
			return errors.New("Trimming is available for GIF output only.")
		}
		return nil
	}
	if r.StartMS < 0 || r.EndMS <= r.StartMS || r.EndMS > MaxSourceMS {
		return errors.New("Choose a valid start and end time within the source video.")
	}
	if r.EndMS-r.StartMS > MaxDuration*1000 {
		return errors.New("GIF clips must be 30 seconds or shorter.")
	}
	if durationMS > 0 && r.EndMS > durationMS {
		return errors.New("The clip cannot end after the source video.")
	}
	return nil
}

func (p *Processor) Process(ctx context.Context, url string, workspace Workspace, request Request, progress func(string, int) error) (Result, error) {
	if err := request.Validate(0); err != nil {
		return Result{}, &Failure{Message: err.Error()}
	}
	if err := progress("downloading", 0); err != nil {
		return Result{}, err
	}
	if request.Metadata == "" {
		entries, err := p.Extractor.Inspect(ctx, url)
		if err != nil {
			return Result{}, err
		}
		if request.Position < 1 || request.Position > len(entries) || entries[request.Position-1].SourceID != request.SourceID {
			return Result{}, &Failure{Message: "The post's media changed. Inspect the post again before downloading."}
		}
		entry := entries[request.Position-1]
		request.Metadata, request.DurationMS = entry.Metadata, entry.DurationMS
	}
	if err := request.Validate(request.DurationMS); err != nil {
		return Result{}, &Failure{Message: err.Error()}
	}
	if err := p.Extractor.Download(ctx, url, request, workspace.Path("source.mp4"), func(percent int) error { return progress("downloading", percent) }); err != nil {
		return Result{}, err
	}
	size, err := workspace.Size("source.mp4", MaxInputBytes)
	if err != nil {
		return Result{}, &Failure{"The source is missing or exceeds the 100 MiB limit.", err}
	}
	info, err := p.Converter.Probe(ctx, workspace.Path("source.mp4"))
	actualMS := info.DurationMS
	if err != nil || actualMS <= 0 {
		return Result{}, &Failure{"The downloaded media could not be read.", err}
	}
	if request.Format == "gif" && request.EndMS > actualMS && request.StartMS < actualMS && (request.DurationMS == 0 || request.EndMS-actualMS <= 250) {
		request.EndMS = actualMS
	}
	if err := request.Validate(actualMS); err != nil {
		return Result{}, &Failure{Message: err.Error()}
	}
	if request.Format == "mp4" {
		target, _ := qualityHeight(request.Quality)
		if target > 0 && (shortEdge(info.Width, info.Height) > target || !info.MP4Codecs()) {
			if err := progress("converting", 0); err != nil {
				return Result{}, err
			}
			if err := p.Converter.Compress(ctx, workspace.Path("source.mp4"), workspace.Path("result.mp4"), request, info, func(percent int) error { return progress("converting", percent) }); err != nil {
				return Result{}, err
			}
			output, err := p.Converter.Probe(ctx, workspace.Path("result.mp4"))
			if err != nil || !output.MP4Container() || !output.MP4Codecs() || shortEdge(output.Width, output.Height) > target || output.Width > info.Width || output.Height > info.Height || abs(output.DurationMS-actualMS) > 300 {
				return Result{}, &Failure{Message: "The compressed MP4 could not be validated.", Cause: err}
			}
			size, err = workspace.Size("result.mp4", MaxInputBytes-1)
			if err != nil {
				return Result{}, err
			}
			if err := workspace.Remove("source.mp4"); err != nil {
				return Result{}, err
			}
			return Result{Bytes: size, DurationMS: actualMS, Width: output.Width, Height: output.Height}, nil
		}
		if !info.MP4Codecs() {
			return Result{}, &Failure{Message: "The source codecs are not supported for MP4 output. Choose GIF instead."}
		}
		if info.MP4Container() {
			if err := workspace.Rename("source.mp4", "result.mp4"); err != nil {
				return Result{}, err
			}
		} else {
			if err := p.Converter.MP4(ctx, workspace.Path("source.mp4"), workspace.Path("result.mp4")); err != nil {
				return Result{}, err
			}
			output, err := p.Converter.Probe(ctx, workspace.Path("result.mp4"))
			if err != nil || !output.MP4Container() || !output.MP4Codecs() || abs(output.DurationMS-actualMS) > 300 {
				return Result{}, &Failure{Message: "The complete MP4 could not be produced.", Cause: err}
			}
			size, err = workspace.Size("result.mp4", MaxInputBytes)
			if err != nil {
				return Result{}, err
			}
			if err := workspace.Remove("source.mp4"); err != nil {
				return Result{}, err
			}
		}
		return Result{Bytes: size, DurationMS: actualMS, Width: info.Width, Height: info.Height}, nil
	}
	if err := progress("converting", 0); err != nil {
		return Result{}, err
	}
	if err := p.Converter.GIF(ctx, workspace.Path("source.mp4"), workspace.Path("result.gif"), request, func(percent int) error { return progress("converting", percent) }); err != nil {
		return Result{}, err
	}
	size, err = workspace.Size("result.gif", MaxGIFBytes-1)
	if err != nil {
		return Result{}, &Failure{"The GIF exceeds the 50 MiB limit. Try a shorter clip.", err}
	}
	output, err := p.Converter.Probe(ctx, workspace.Path("result.gif"))
	if err != nil || output.VideoCodec != "gif" || abs(output.DurationMS-(request.EndMS-request.StartMS)) > 300 {
		return Result{}, &Failure{"The complete GIF could not be produced. Try a shorter clip.", err}
	}
	if err := workspace.Remove("source.mp4"); err != nil {
		return Result{}, err
	}
	return Result{Bytes: size, DurationMS: actualMS, EndMS: request.EndMS, Width: output.Width, Height: output.Height}, nil
}
func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
