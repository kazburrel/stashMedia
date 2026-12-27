package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type FFmpeg struct {
	Runner              Runner
	Binary, ProbeBinary string
}

func conversionProgress(durationMS int64, offset, span int, progress func(int) error) *progressWriter {
	return newProgressWriter(func(line string) error {
		if !strings.HasPrefix(line, "out_time_us=") {
			return nil
		}
		value, err := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_us="), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || durationMS <= 0 {
			return nil
		}
		return progress(min(99, offset+max(0, int(value/float64(durationMS*1000)*float64(span)))))
	})
}

func (p *FFmpeg) GIF(ctx context.Context, source, output string, request Request, progress func(int) error) error {
	settings, err := GIFPreset(request.GIFPreset)
	if err != nil {
		return err
	}
	palette := filepath.Join(filepath.Dir(output), "palette.png")
	defer os.Remove(palette)
	duration := request.EndMS - request.StartMS
	trim := []string{"-ss", fmt.Sprintf("%.3f", float64(request.StartMS)/1000), "-i", source, "-t", fmt.Sprintf("%.3f", float64(duration)/1000)}
	base := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "1", "-protocol_whitelist", "file,pipe"}
	filter := fmt.Sprintf("fps=%d,scale=w='min(iw,%d)':h='min(ih,%d)':force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos", settings.FPS, settings.Width, settings.Height)
	first := append(append([]string{}, base...), trim...)
	first = append(first, "-an", "-vf", fmt.Sprintf("%s,palettegen=max_colors=%d:stats_mode=diff", filter, settings.Colors), "-frames:v", "1", "-update", "1", "-threads", "1", "-progress", "pipe:1", "-nostats", palette)
	if err := p.Runner.Run(ctx, conversionProgress(duration, 0, 45, progress), p.Binary, first...); err != nil {
		return &Failure{"GIF palette generation failed. Try a shorter clip.", err}
	}
	if err := progress(45); err != nil {
		return err
	}
	second := append(append([]string{}, base...), "-ss", fmt.Sprintf("%.3f", float64(request.StartMS)/1000), "-i", source, "-i", palette, "-t", fmt.Sprintf("%.3f", float64(duration)/1000))
	second = append(second, "-an", "-filter_complex_threads", "1", "-filter_complex", fmt.Sprintf("[0:v]%s[v];[v][1:v]paletteuse=dither=bayer:bayer_scale=3", filter), "-threads", "1", "-loop", "0", "-fs", strconv.FormatInt(MaxGIFBytes, 10), "-progress", "pipe:1", "-nostats", output)
	if err := p.Runner.Run(ctx, conversionProgress(duration, 45, 54, progress), p.Binary, second...); err != nil {
		return &Failure{"GIF conversion failed. Try a shorter clip.", err}
	}
	return nil
}

func (p *FFmpeg) Compress(ctx context.Context, source, output string, request Request, info Info, progress func(int) error) error {
	target, err := qualityHeight(request.Quality)
	if err != nil || target <= 0 {
		return errors.New("Choose a smaller video quality before compressing.")
	}
	width, height := fitDimensions(info.Width, info.Height, target)
	if !boundedDimensions(width, height) || width > info.Width || height > info.Height {
		return errors.New("Invalid compression dimensions.")
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "1", "-protocol_whitelist", "file,pipe", "-i", source, "-map", "0:v:0", "-map", "0:a:0?", "-vf", fmt.Sprintf("scale=%d:%d:flags=bicubic", width, height), "-filter_threads", "1", "-c:v", "libx264", "-preset", "veryfast", "-crf", "25", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", "-fs", strconv.FormatInt(MaxInputBytes, 10), "-progress", "pipe:1", "-nostats", output}
	if err := p.Runner.Run(ctx, conversionProgress(info.DurationMS, 0, 99, progress), p.Binary, args...); err != nil {
		return &Failure{"Video compression failed. Try an existing source quality or Original.", err}
	}
	return nil
}

type Info struct {
	Width       int
	Height      int
	DurationMS  int64
	Container   string
	Brand       string
	VideoCodec  string
	AudioCodecs []string
}

func (i Info) MP4Container() bool {
	if !slices.Contains(strings.Split(i.Container, ","), "mp4") {
		return false
	}
	brand := strings.ToLower(strings.TrimSpace(i.Brand))
	if brand == "" {
		return i.Container == "mp4"
	}
	return slices.Contains([]string{"isom", "iso2", "iso3", "iso4", "iso5", "iso6", "iso7", "iso8", "iso9", "avc1", "mp41", "mp42", "dash", "m4v", "m4a", "f4v", "msnv", "cmfc", "cmfs"}, brand)
}

func (i Info) MP4Codecs() bool {
	if i.VideoCodec != "h264" {
		return false
	}
	for _, codec := range i.AudioCodecs {
		if codec != "aac" && codec != "mp3" {
			return false
		}
	}
	return true
}

func (p *FFmpeg) MP4(ctx context.Context, source, output string) error {
	return p.Runner.Run(ctx, io.Discard, p.Binary, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-protocol_whitelist", "file,pipe", "-i", source, "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-movflags", "+faststart", "-fs", strconv.FormatInt(MaxInputBytes, 10), output)
}

func (p *FFmpeg) Probe(ctx context.Context, path string) (Info, error) {
	output := &limitedBuffer{limit: 8192}
	if err := p.Runner.Run(ctx, output, p.ProbeBinary, "-v", "error", "-protocol_whitelist", "file,pipe", "-show_entries", "format=duration,format_name:format_tags=major_brand:stream=width,height,codec_name,codec_type", "-of", "json", path); err != nil {
		return Info{}, err
	}
	var info struct {
		Format struct {
			Duration string `json:"duration"`
			Name     string `json:"format_name"`
			Tags     struct {
				Brand string `json:"major_brand"`
			} `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Codec  string `json:"codec_name"`
			Type   string `json:"codec_type"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output.Bytes(), &info); err != nil {
		return Info{}, err
	}
	result := Info{Container: info.Format.Name, Brand: info.Format.Tags.Brand}
	videos := 0
	for _, stream := range info.Streams {
		if stream.Type == "audio" {
			result.AudioCodecs = append(result.AudioCodecs, stream.Codec)
		}
		if stream.Type != "video" {
			continue
		}
		videos++
		if !boundedDimensions(stream.Width, stream.Height) {
			return Info{}, errors.New("unsupported video dimensions")
		}
		result.VideoCodec = stream.Codec
		result.Width, result.Height = stream.Width, stream.Height
	}
	if videos != 1 || result.VideoCodec == "" {
		return Info{}, errors.New("unsupported video streams")
	}
	seconds, err := strconv.ParseFloat(info.Format.Duration, 64)
	if err != nil || seconds <= 0 || seconds > 86400 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return Info{}, errors.New("invalid duration")
	}
	result.DurationMS = int64(math.Round(seconds * 1000))
	return result, nil
}
